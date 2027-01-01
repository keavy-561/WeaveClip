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
# 前置：Rust 1.77+、Go 1.22+、Node 20 + pnpm 9、FFmpeg
cd desktop
pnpm install                        # 安装 @tauri-apps/cli（2.x，锁文件已提交）
bash scripts/build-sidecar.sh       # 生成 src-tauri/binaries/weaveclip-server-<host>
bash scripts/fetch-ffmpeg.sh        # 可选：随包 FFmpeg；开发时可直接用 PATH 中的 ffmpeg
pnpm -C ../web install
pnpm tauri dev                      # 前端热更新（localhost:3000 代理到 sidecar）
```

## 打桌面包

```bash
cd desktop
pnpm install
pnpm -C ../web install
bash scripts/build-sidecar.sh
bash scripts/fetch-ffmpeg.sh        # 需先把 FFMPEG_BIN / FFPROBE_BIN 指向可取用的可执行文件
pnpm tauri build                    # beforeBuildCommand 自动构建 web 并 stage 到 resources/web-dist；产物：src-tauri/target/release/bundle/{nsis,dmg,deb,app}
```

`pnpm tauri build --target <triple>` 可交叉指定目标；`tauri.conf.json` 的 `frontendDist` 为 `../../web/dist`（相对 `src-tauri` 目录解析到仓库 `web/dist`）。

### CI 自动构建（`.github/workflows/desktop.yml`）

- 触发：`workflow_dispatch` 手动触发，或推送 `v*` 标签（自动附加安装包到 GitHub Release）。
- 平台：`macos-latest`（Apple Silicon `aarch64-apple-darwin`，dmg/app）、`windows-latest`（`x86_64-pc-windows-msvc`，nsis/msi）、`ubuntu-22.04`（`x86_64-unknown-linux-gnu`，deb）。
- 内置 FFmpeg：Linux / Windows 下载 BtbN 静态构建（gpl）复制到 `src-tauri/resources/{ffmpeg,ffprobe}/`；macOS 用 Homebrew 安装后由 `fetch-ffmpeg.sh` 复制。
- 可选签名 Secrets：
  - macOS：`APPLE_CERTIFICATE`（base64 p12）、`APPLE_CERTIFICATE_PASSWORD`、`APPLE_SIGNING_IDENTITY`；公证再配 `APPLE_ID`、`APPLE_PASSWORD`、`APPLE_TEAM_ID`。未配置时使用 `signingIdentity: "-"`（ad-hoc）。
  - Windows：`WINDOWS_CERTIFICATE`（base64 pfx）、`WINDOWS_CERTIFICATE_PASSWORD`。配置后 workflow 会把证书导入 `Cert:\CurrentUser\My`，并在 `src-tauri/tauri.ci.json` 写入 `certificateThumbprint` 后通过 `--config` 叠加给 Tauri。
- 产物：每个平台上传 artifact `weaveclip-desktop-<target>`；`v*` 标签还会把安装包加入 Release。

发布后在 `web/src/pages/Landing/DownloadPage.tsx` 的 `DESKTOP_RELEASES.platforms.*.url/size` 填入链接与体积，官网下载页会自动从“即将发布”切换为可下载。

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

- 桌面安装包由 GitHub Actions `desktop.yml` 构建；本仓库开发 VM 无 Rust/GTK 环境，本地未执行 `cargo check` / `tauri build`，首次 CI 运行前需关注各平台构建日志。
- 代码签名 / 公证依赖外部证书 Secrets；未配置时产物未签名（macOS 为 ad-hoc），Windows SmartScreen 与 macOS Gatekeeper 会提示。
- 未做代码签名时 Linux 仅产出 deb（未配置 AppImage/rpm）。
