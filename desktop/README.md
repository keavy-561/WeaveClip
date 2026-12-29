# WeaveClip 桌面端（Tauri 2）

桌面客户端 = **Tauri 外壳 + 随包分发的 Go 后端（sidecar）+ 前端静态资源 + FFmpeg**。
Go 后端以单机模式运行在本机（SQLite、本地磁盘、进程内队列、用户自定义 API Key），云端只使用 Cloudflare 统一身份认证。

```text
desktop/
├── src-tauri/
│   ├── tauri.conf.json         # 窗口 / CSP / bundle（externalBin、resources）
│   ├── capabilities/default.json
│   ├── keys/jwt-public.pem     # 认证微服务公钥（ES256），由 auth-worker/scripts/gen-keys.mjs 生成
│   │   ├── binaries/              # sidecar 产物（不提交）
│   ├── resources/
│   │   ├── web-dist/           # scripts/stage-frontend.mjs 从 web/dist 复制
│   │   ├── ffmpeg/ ffprobe/    # scripts/fetch-ffmpeg.sh
│   └── src/lib.rs              # 启动 sidecar、探测 /api/health、创建窗口加载 http://127.0.0.1:<port>
├── src-tauri/binaries/         # sidecar 产物（不提交）
└── scripts/
```

## 为什么窗口加载 `http://127.0.0.1:<port>` 而不是 `tauri://`

Google Identity Services 与 Cloudflare Worker 的 CORS 都需要真实的 http(s) origin。
由 Go 进程直接托管官网 + 编辑器（`STATIC_DIR`），origin 固定为 `http://127.0.0.1:3719`，把它加入：
- Google OAuth Client 的 **Authorized JavaScript origins**
- Worker `[vars] ALLOWED_ORIGINS`

## 本地开发

```bash
# 前置：Rust 1.77+、Go 1.22+、pnpm、FFmpeg
cd desktop
scripts/build-sidecar.sh            # 生成 src-tauri/binaries/weaveclip-server-<host>
scripts/fetch-ffmpeg.sh             # 可选：随包 FFmpeg；开发时可直接用 PATH 中的 ffmpeg
pnpm -C ../web install
pnpm tauri dev                      # 前端热更新（localhost:3000 代理到 sidecar）
```

## 打桌面包

```bash
cd desktop
pnpm -C ../web build
node scripts/stage-frontend.mjs     # 复制 web/dist -> resources/web-dist
scripts/build-sidecar.sh
scripts/fetch-ffmpeg.sh
pnpm tauri build                    # 产物：src-tauri/target/release/bundle/{nsis,dmg,app}
```

把安装包上传到 GitHub Releases 后，在 `web/src/pages/Landing/DownloadPage.tsx` 的 `DESKTOP_RELEASES.platforms.*.url/size` 填入链接与体积，官网下载页会自动从“即将发布”切换为可下载。

## 换成正式公钥

```bash
cd auth-worker && node scripts/gen-keys.mjs --out ./.keys
# 私钥：npx wrangler secret put JWT_PRIVATE_KEY < ./.keys/jwt-private.pem
cp ./.keys/jwt-public.pem ../desktop/src-tauri/keys/jwt-public.pem
```

## 设计要点

- 窗口不是 `tauri://` 协议：Rust 在 `setup` 中创建 `WebviewWindowBuilder` 并加载 `http://127.0.0.1:<port>`，前端资源由 Go sidecar 托管（`resources/web-dist`），页面与 `/api` 同源，前端构建只需 `VITE_API_MODE=real` 且不设置 `VITE_API_BASE_URL`。
- sidecar 用 `tauri-plugin-shell` 的 `app.shell().sidecar("weaveclip-server")` 启动，不开放给 JS；窗口能力只给 `core:default`。
- FFmpeg 优先使用随包资源，缺失时 Go 侧回退到 `PATH`。
- 认证公钥在编译期 `include_str!` 嵌入；换成正式公钥后重新 `cargo build` 即可。

## 已知限制

- 当前仓库的 GitHub App 令牌没有 `workflow` 权限，无法在 CI 中自动构建桌面包；需在本地或自建 runner 上执行上述命令。
- 本仓库的开发 VM 没有 Rust/GTK 环境，`cargo check` 需在开发机执行；配置与资源路径已按 Tauri 2 的校验规则核对。
- 代码签名 / 公证（Windows Authenticode、macOS notarization）需要开发者证书，当前产物未签名。
