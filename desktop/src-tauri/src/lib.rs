//! WeaveClip 桌面端外壳（Tauri 2）。
//!
//! 职责只有三件事：
//! 1. 以 sidecar 方式启动随安装包分发的 Go 后端（`binaries/weaveclip-server`，单机模式：
//!    SQLite + 本地磁盘 + 进程内队列，见 server/README 的“单机 / 桌面端运行模式”）；
//! 2. 等待 `GET /api/health` 就绪；
//! 3. 创建主窗口并加载 `http://127.0.0.1:<port>`——官网与编辑器静态资源由 Go 进程托管
//!    （STATIC_DIR → resources/web-dist），这样页面与 API 同源，Google 登录的 origin 也是一个
//!    真实的 http 来源，可以加入 Google 授权来源与 Worker 的 ALLOWED_ORIGINS。
//! 退出时结束 sidecar 进程。

use std::net::{TcpListener, TcpStream};
use std::path::PathBuf;
use std::time::{Duration, Instant};

use tauri::{AppHandle, Manager, State, WebviewUrl, WebviewWindowBuilder};
use tauri_plugin_shell::process::CommandChild;
use tauri_plugin_shell::ShellExt;

/// 固定起始端口；被占用时自动顺延（多实例 / 开发时 vite 占用）。
const DEFAULT_PORT: u16 = 3719;
const HEALTH_TIMEOUT: Duration = Duration::from_secs(20);

struct DesktopState {
    backend_port: u16,
}

struct Sidecar(std::sync::Mutex<Option<CommandChild>>);

fn pick_port() -> u16 {
    let base = std::env::var("WEAVECLIP_PORT")
        .ok()
        .and_then(|v| v.parse::<u16>().ok())
        .unwrap_or(DEFAULT_PORT);
    (base..base + 50)
        .find(|p| TcpListener::bind(("127.0.0.1", *p)).is_ok())
        .unwrap_or(base)
}

fn app_data_dir(app: &AppHandle) -> PathBuf {
    let dir = app
        .path()
        .app_data_dir()
        .unwrap_or_else(|_| PathBuf::from("."));
    let _ = std::fs::create_dir_all(&dir);
    dir
}

/// 随包资源里的 FFmpeg；不存在时返回 None，由 Go 侧回退到 PATH。
fn bundled_tool(app: &AppHandle, dir: &str, exe: &str) -> Option<String> {
    let p = app.path().resource_dir().ok()?.join("resources").join(dir).join(exe);
    p.exists().then(|| p.to_string_lossy().into_owned())
}

/// 启动 Go sidecar。运行时环境变量全部在这里注入，密钥与数据目录都指向用户应用数据目录。
fn spawn_backend(app: &AppHandle, port: u16) -> tauri_plugin_shell::Result<CommandChild> {
    let data_dir = app_data_dir(app);
    let storage_dir = data_dir.join("storage");
    let _ = std::fs::create_dir_all(&storage_dir);

    let (ffmpeg_exe, ffprobe_exe) = if cfg!(windows) { ("ffmpeg.exe", "ffprobe.exe") } else { ("ffmpeg", "ffprobe") };
    let resource_dir = app.path().resource_dir().ok();
    let static_dir = resource_dir
        .as_ref()
        .map(|d| d.join("resources").join("web-dist"))
        .filter(|p| p.join("index.html").exists())
        .map(|p| p.to_string_lossy().into_owned())
        .or_else(|| std::env::var("STATIC_DIR").ok())
        .unwrap_or_else(|| "../web/dist".to_string());

    let mut cmd = app.shell().sidecar("weaveclip-server")?;
    cmd = cmd
        .env("APP_ENV", "desktop")
        .env("SERVER_PORT", port.to_string())
        .env("DATABASE_DRIVER", "sqlite")
        .env("DATABASE_SQLITE_PATH", data_dir.join("weaveclip.db"))
        .env("MOCK_STORAGE_DIR", &storage_dir)
        .env("STATIC_DIR", static_dir)
        .env("REDIS_ADDR", "") // 进程内队列
        .env("AUTH_MODE", "cloudflare") // 桌面端只校验 Cloudflare 认证微服务签发的 token
        .env("CF_AUTH_PUBLIC_KEY_PEM", include_str!("../../keys/jwt-public.pem"))
        .env("GIN_MODE", "release");
    if let Some(p) = bundled_tool(app, "ffmpeg", ffmpeg_exe) {
        cmd = cmd.env("FFMPEG_BINARY_PATH", p);
    }
    if let Some(p) = bundled_tool(app, "ffprobe", ffprobe_exe) {
        cmd = cmd.env("FFPROBE_PATH", p);
    }
    // 透传自定义的认证微服务地址（如绑定正式域名后的 JWKS）
    if let Ok(v) = std::env::var("CF_AUTH_JWKS_URL") {
        if !v.trim().is_empty() {
            cmd = cmd.env("CF_AUTH_JWKS_URL", v);
        }
    }
    let (_events, child) = cmd.spawn()?;
    Ok(child)
}

fn wait_ready(port: u16, timeout: Duration) -> bool {
    let start = Instant::now();
    while start.elapsed() < timeout {
        if TcpStream::connect_timeout(&format!("127.0.0.1:{port}").parse().unwrap(), Duration::from_secs(1)).is_ok() {
            return true;
        }
        std::thread::sleep(Duration::from_millis(250));
    }
    false
}

#[tauri::command]
fn backend_origin(state: State<'_, DesktopState>) -> String {
    format!("http://127.0.0.1:{}", state.backend_port)
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    let app = tauri::Builder::default()
        .plugin(tauri_plugin_shell::init())
        .invoke_handler(tauri::generate_handler![backend_origin])
        .setup(|app| {
            let handle = app.handle().clone();
            let port = pick_port();
            let child = spawn_backend(&handle, port).map_err(|e| format!("failed to start weaveclip-server sidecar: {e}"))?;
            app.manage(Sidecar(std::sync::Mutex::new(Some(child))));
            app.manage(DesktopState { backend_port: port });

            let origin = format!("http://127.0.0.1:{port}");
            let win = WebviewWindowBuilder::new(app, "main", WebviewUrl::External(origin.parse()?))
                .title("WeaveClip 织剪")
                .inner_size(1440.0, 900.0)
                .min_inner_size(1100.0, 700.0)
                .center()
                .build()?;
            // Go 进程首次启动要先建库，窗口先显示加载态，就绪后刷新到应用
            std::thread::spawn(move || {
                if !wait_ready(port, HEALTH_TIMEOUT) {
                    eprintln!("weaveclip-server did not become ready within {HEALTH_TIMEOUT:?}");
                }
                let _ = win.eval("window.__WEAVECLIP_BACKEND_READY__ = true;");
            });
            Ok(())
        })
        .build(tauri::generate_context!())
        .expect("error while building WeaveClip desktop");

    app.run(|app, event| {
        if let tauri::RunEvent::Exit = event {
            if let Some(state) = app.try_state::<Sidecar>() {
                if let Ok(mut guard) = state.0.lock() {
                    if let Some(child) = guard.take() {
                        let _ = child.kill();
                    }
                }
            }
        }
    });
}
