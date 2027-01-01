<div align="center">
  <img src="doc/images/logo.svg" width="88" height="88" alt="WeaveClip Logo" />
  <h1>WeaveClip · 织剪</h1>
  <p><strong>对着你的素材说话，得到你想要的视频</strong></p>
  <p><em>Talk to your footage. Get the video you mean.</em></p>

  <p>
    <a href="https://github.com/keavy-561/WeaveClip/actions/workflows/ci.yml"><img src="https://github.com/keavy-561/WeaveClip/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
    <img src="https://img.shields.io/badge/React-18.3-61DAFB?logo=react&logoColor=black" alt="React 18" />
    <img src="https://img.shields.io/badge/TypeScript-5.6-3178C6?logo=typescript&logoColor=white" alt="TypeScript 5.6" />
    <img src="https://img.shields.io/badge/assistant--ui-0.16-8B7CFF" alt="assistant-ui" />
    <img src="https://img.shields.io/badge/Tailwind_CSS-v4-38BDF8?logo=tailwindcss&logoColor=white" alt="Tailwind CSS v4" />
    <img src="https://img.shields.io/badge/BoardUI-React_Aria-155DFC" alt="BoardUI" />
    <img src="https://img.shields.io/badge/Go-1.23+-00ADD8?logo=go&logoColor=white" alt="Go" />
    <img src="https://img.shields.io/badge/Cloudflare_Workers_+_D1-Auth-F38020?logo=cloudflare&logoColor=white" alt="Cloudflare Workers + D1" />
    <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-green.svg" alt="MIT License" /></a>
  </p>

  <p>
    <strong>简体中文</strong> · <a href="./README.en.md"><strong>English</strong></a>
  </p>
</div>

---

WeaveClip（织剪）是一个 **AI Native 视频剪辑工作台**：官网首页 + 登录后网页演示版 + 专业五区编辑器 + Go 剪辑渲染后端 + Cloudflare 统一身份认证微服务。编辑器的对标对象是剪映专业版，但灵魂不同：**AI 不做黑盒替剪，而是你的剪辑副驾**。每次对话生成的都是一份**可预览、可应用、可撤销的“剪辑修改单”**——你确认之后，它才落到正式时间线上。

> **产品形态现状**：官网（`/`）与登录页（`/login`）已上线，登录后的网页端为**演示版**（`/app`，基础演示功能 + 轻量 WebM 导出）；完整上传、真实大模型 / Whisper 与 FFmpeg 成片由 Go 后端 / 自托管部署提供；**桌面端已提供 Tauri 2 外壳（`desktop/`，Go 后端作为 sidecar 随包安装到本机），安装包需在有 Rust 工具链的机器上构建，见 [`desktop/README.md`](./desktop/README.md)**。

> 以下截图全部来自真实前端运行画面，非纯静态设计稿。

![WeaveClip 专业编辑器实拍](doc/images/ui-editor.jpg)

### 🎨 界面预览（全新 UI 2.0）

| 首页与草稿箱 | AI 创作引导 |
| :---: | :---: |
| <img src="doc/images/ui-home.jpg" alt="首页与草稿箱" width="480" /> | <img src="doc/images/ui-create.jpg" alt="AI 创作引导" width="480" /> |
| **AI 织剪栏与多轨时间轴** | **右侧滑出导出抽屉** |
| <img src="doc/images/ui-editor.jpg" alt="专业编辑器与修改单" width="480" /> | <img src="doc/images/ui-export.jpg" alt="导出抽屉" width="480" /> |

<details>
  <summary>查看视觉规范画板（Deep Graphite + 织青 / 编织紫 Token 体系）</summary>
  <br />
  <img src="doc/images/ui-design-system.jpg" alt="视觉规范与组件" width="960" />
</details>

### 🧭 双强调色语言：一眼分清“手剪”与“AI”

| 颜色 | Token | 语义 |
| --- | --- | --- |
| **织青 `#2DD4BF`** | `weave-teal` | **手动操作**：选中片段边框、播放头、主按钮、已应用状态 |
| **编织紫 `#8B7CFF`** | `weave-ai` | **AI 语义**：织剪对话入口、修改单卡片、待应用预览、快捷指令 |
| **深石墨分层** | `weave-bg #131417` / `weave-panel #1B1C20` / `weave-elev #24262B` | 高密度专业工具底色，时间码统一 `JetBrains Mono` 等宽对齐 |

### 🔥 核心能力

| 模块 | 当前状态 | 说明 |
| --- | --- | --- |
| **AI 织剪副驾（assistant-ui）** | ✅ 真模型流式 | 基于 `@assistant-ui/react` 与自定义 `ChatModelAdapter`；Real 模式调用 OpenAI 或 Anthropic 原生流式接口逐 token 推理，服务端从模型 JSON 流中实时提取自然语言回复下发 `delta`，确认修改单后才落库 |
| **修改单预览 / 应用 / 撤销** | ✅ 闭环可用 | 预览时时间轴高亮受影响片段而不改动正式 DSL；应用后生成原生 `EditingOperation`，支持一键回退本次修改或 `Ctrl/⌘Z` |
| **五区专业编辑器** | ✅ 可用 | 顶栏（撤销/重做/磁吸/品牌库/导出）· 左侧 9 类工具面板 · 16:9 / 9:16 / 1:1 预览台（rAF 时钟 + 真实 `<video>` 多轨同步解码预览，按 `trimIn`/`speed` 逐帧对齐，叠加参数与字幕实时生效）· 右侧五 Tab 参数检查器 |
| **多轨时间轴** | ✅ 交互完整 | T1 字幕 / V2 画中画 / V1 主视频 / A1 配乐；Pointer 拖拽移动、左右边缘修剪、相邻边缘磁吸、播放头点击/拖动定位、删除自动压实 |
| **首页 / 草稿箱 & AI 创作引导** | ✅ 全链路打通 | 草稿搜索与筛选；创作页 4 幕大纲调用真实 `POST /api/ai/outline`（配模型 Key 时走真实 LLM，未配 Key 时明确标注启发式规则）；`/generate` 透传画幅、目标时长与自动字幕/自动配乐开关，编辑器后台追踪生成进度并在完成后自动加载新时间线 |
| **品牌库** | ✅ 可用 | 自定义品牌色实时写入 Tailwind v4 CSS Token `--color-weave-teal` |
| **素材洞察与自动字幕** | ✅ 闭环可用 | 编辑器 AI 面板一键触发 `/analyze`（场景切换、本地 Whisper 或 Whisper API 转写、Vision 高光识别），实时展示进度与高光点；支持单点插入高光片段（可撤销）与一键把转写对齐生成字幕轨（自动避让重叠） |
| **多格式导出抽屉** | ✅ 真实 FFmpeg 出片 | 支持 MP4 / MOV / WebM 三种封装与高中低三档画质，导出前自动保存最新时间线；进度接入 `/ws/render/:id` WebSocket 实时推送并以 HTTP 轮询兜底，完成后经 JWT 鉴权代理下载成片 |
| **Go 剪辑与渲染后端** | ✅ 全要素合成 | DSL → FFmpeg `filter_complex` 纯函数编译：主轨变速/调色/位移缩放旋转/空隙黑场/转场、画中画叠加与色度键抠像、原声+多路配乐混音（变速/保调/降噪/音量）、带样式 ASS 中文字幕烧录；支持 Whisper API 转写与 Vision 分析 |

### 🛠 前端技术栈

| 领域 | 选型 | 为什么选它 |
| --- | --- | --- |
| AI 对话与组件原语 | **assistant-ui 0.16** (`@assistant-ui/react`) | `ThreadPrimitive` / `MessagePrimitive` / `ComposerPrimitive` / `ThreadPrimitive.Suggestion` 开箱即用，自定义 `ChatModelAdapter` 支持流式与 `data` part，无需手搓聊天状态机 |
| 应用内组件底座 | **Radix UI + shadcn 风格原子组件** | 无样式可访问性底座（Slider、Switch、Dialog、Slot），视觉完全由我们掌控，摆脱后台味 |
| 官网 / 登录页组件 | **BoardUI 原生免费组件**（React Aria + Tailwind v4，源码拷入 `web/src/components/base`） | Button / ButtonLink / SocialButton / Input / Badge 等 copy-paste 源码直接使用，风格对齐参考站而不必手搓；付费组件按需用自研复刻库 lumiDesign 思路补齐 |
| 样式体系 | **Tailwind CSS v4** (`@tailwindcss/vite`) | `@theme` Token 驱动深色石墨色板与品牌色动态切换，无 SCSS 全局注入负担 |
| 编辑器状态 | **Zustand 5 + Immer 10** | 高性能局部订阅 + 不可变快照撤销/重做栈；拖拽/滑杆使用瞬态事务合并成单次撤销 |
| 构建与框架 | **React 18.3 · TypeScript 5.6 · Vite 6** | 与 assistant-ui `peerDependencies`（React 18/19）完美兼容，保持低升级成本 |
| 数据与多语言 | **TanStack Query 5 · Axios · i18next** | 服务端状态缓存与请求解耦；`zh.json` / `en.json` 双语由 CI `check:i18n` 强校验 |
| 测试 | **Vitest 4 · Testing Library · jsdom** | 13 个测试文件、81 个用例覆盖剪辑纯函数、Store 撤销、AI 意图解析、assistant-ui 真实流式应用修改单、官网 / 登录页 / 轻量导出纯函数与多页面交互 |

### 🏗 系统架构

```mermaid
flowchart LR
    subgraph Web["React 18 + TypeScript 前端"]
      UI["Tailwind v4 + Radix UI 组件"] --> Store["Zustand + Immer 编辑器状态 / 撤销栈"]
      AI["assistant-ui Thread / Composer"] --> Adapter["自定义 ChatModelAdapter"]
      Adapter --> Store
      AI --> Proposal["剪辑修改单卡片 data part"]
      Proposal --> Store
    end

    Store -->|"REST /api"| API["Go Gin API Server"]
    Adapter -->|"POST /chat · Mock 或 Real"| API
    API --> DB[("PostgreSQL")]
    API --> OBJ[("MinIO 对象存储")]
    API --> Queue["Redis / Asynq 任务队列"]
    Queue --> Worker["Go Worker + FFmpeg 编译器<br/>场景检测 / Whisper ASR / Vision"]
    Worker -->|"WebSocket 进度 /ws"| Web
```

### 💳 云端模板、支付与可观测性

| 部分 | 实现 |
| --- | --- |
| **云端模板** | `templates` 表（迁移 005）+ GORM / Mock 仓库；启动时幂等写入 6 套内置模板（美食卡点 / 赛博城市夜景 / 数码开箱 / 旅行电影感 / 知识口播 / 萌宠日常），支持用户自建与删除（内置和他人模板不可删）。`GET/POST/DELETE /api/templates`；首页模板卡片在真实模式下拉取云端模板并把 `prompt` 预填到 `/create`，离线回退本地目录 |
| **支付后端（Stripe Checkout）** | `orders` 表 + `users.plan/plan_expires_at`（迁移 006）；`GET /api/billing/plans`（免费 / Pro 月付 ¥29 / Pro 年付 ¥199）、`POST /api/billing/checkout`（服务端创建 Stripe Checkout Session，`price_data` 无需预建 Price）、`POST /api/billing/webhook`（`Stripe-Signature` HMAC-SHA256 验签 + ±5 分钟容忍窗，金额/币种核对，幂等履约，续费顺延）、`GET /api/billing/subscription` 与 `/orders`。未配置 `STRIPE_SECRET_KEY` 时下单返回 503 `BILLING_NOT_CONFIGURED` |
| **可观测性** | `GET /api/metrics` 输出 Prometheus 文本：HTTP 请求计数与耗时（按路由模板）、队列入队/处理计数、队列 `pending/active/scheduled/retry` 深度、uptime 与 goroutines；`METRICS_TOKEN` 可开启 Bearer/`?token=` 保护；`docker-compose.yml` 内置 `asynqmon`（:8081）队列监控面板 |

### 🔁 OpenFilm 协议互通

| 部分 | 实现 |
| --- | --- |
| **协议互通（OpenFilm Protocol 0.1）** | [OpenFilm](https://github.com/openfilm/openfilm)（MIT，开源 AI 视频 agent）用 `film.html` 描述影片，WeaveClip 用时间线 DSL；两者渲染栈不同，因此 WeaveClip 以 Go 独立实现该协议的解析 / 生成（`server/internal/interchange`，未复制其源码，归属见 `THIRD_PARTY_NOTICES.md`）。**导入** `POST /api/projects/:id/interchange/openfilm/import`：上传 OpenFilm 工程 zip（或单个 `film.html`），包内媒体入库为项目素材，`<video>/<img>/<audio>` 片段、`#t=in,out`、`speed/volume`、舞台盒子位置、`rotate/opacity`、`overrides.fade` 与 `<track kind="captions">` 字幕转换为时间线新版本，无法对应的特性逐条告警；**导出** `POST /api/projects/:id/interchange/openfilm/export`：最新时间线生成含 `film.html` + WebVTT 字幕 + 媒体本体的 zip，可在 OpenFilm 中直接打开。编辑器素材面板与导出抽屉各有入口 |

### 🎞️ 双渲染模式（快速 / 特效）

| 部分 | 实现 |
| --- | --- |
| **快速模式（默认）** | 现有 Go + FFmpeg 管线：DSL → `filter_complex` 纯函数编译，省资源、渲染快。不支持的转场/动画/特效名逐条写入 `warnings`（忽略但如实告知，不静默丢弃） |
| **特效模式** | 同一份时间线 DSL 经 `interchange.ExportOpenFilm` 生成 OpenFilm Protocol 0.1 工程（`film.html` + WebVTT + 媒体本体），交给 [OpenFilm](https://github.com/openfilm/openfilm)（MIT，npm 运行时依赖 `openfilm@1.0.0`，未复制源码）的 Playwright Chromium **逐帧渲染**管线出片，支持网页动效与复杂动画。适配层 `effects-renderer/render.mjs` + Go `internal/effects.Runner`（JSON lines 进度协议、`--check` 环境自检）；产物与快速模式同一存储布局。**耗时与 CPU/内存占用明显高于快速模式**（基准见 `doc/render-modes-benchmark.md`），导出抽屉选中时会提示 |
| **选择与记忆** | 导出抽屉模式双卡选择，`localStorage` 记住上次选择；`POST /api/projects/:id/render` 传 `mode: fast|effects`。特效渲染器不可用（依赖/浏览器未安装）→ 503 `EFFECTS_RENDERER_UNAVAILABLE` **明确失败，不静默回退**快速模式 |
| **双向告警** | 快速模式独有的降噪/补帧/保调、ASS 字幕动画、画质档位在特效模式不生效；特效模式的网页动效在快速模式不支持——两个方向的不支持特性都逐条进 `renders.warnings`，随状态查询与 WS completed 下发，前端完成后逐条展示 |

### 🌐 官网、统一身份认证与网页演示版

| 部分 | 实现 |
| --- | --- |
| **官网首页 `/`** | 参考 ai4picture.gemmae.dev 的深色沉浸 Hero + 白色内容区视觉：悬浮玻璃导航、蓝 `#155dfc` / 白色胶囊按钮、特性三列标签、浏览器框大图、六项能力卡片、三步工作流截图切换、模型 / 工具 / 基础设施 pill 矩阵、深色 CTA 与四栏页脚；中英双语一键切换；使用 BoardUI 原生 Button / ButtonLink 等组件（React Aria） |
| **登录页 `/login`** | 浅色分栏设计（左侧品牌面板 + 右侧登录卡片）。默认开放 Google 注册 / 登录与演示账号一键登录：远程模式下用 Google Identity Services 官方按钮（`GET /v1/auth/config` 拉取 Client ID），演示账号一键签发 `role=demo` 会话；接入 Cloudflare Turnstile 人机验证（失败自动重置）。**Apple 登录与微信扫码登录代码已就绪**：Worker 配置 `APPLE_CLIENT_ID` / `WECHAT_APP_ID` + `WECHAT_APP_SECRET` 后 `/v1/auth/config` 的 `providers` 自动置真，前端按开关启用（Apple 弹窗 SDK、微信扫码跳转 + `state` 校验回调），未配置时按钮保持禁用并标注“即将开放”；邮箱验证码入口仍禁用 |
| **统一身份认证微服务 `auth-worker/`** | Cloudflare Worker + D1，零运行时依赖（Web Crypto 实现 JWT；生产推荐 `JWT_PRIVATE_KEY` 的 ES256 非对称签名，`GET /v1/auth/keys` 下发公钥，本地开发可回退 HS256）。Google ID Token 经 JWKS RS256 校验（`aud` / `iss` / `exp` / `nbf` / `email_verified`）；access 1h + refresh 30d（D1 落库、每次轮换、复用已撤销 token 吊销该用户全部会话）；Turnstile siteverify；Resend 6 位邮箱验证码（哈希含 pepper、10 分钟、5 次失败锁定、60s 冷却，默认关闭）；D1 原子计数 IP / 邮箱限流；CORS 白名单与 16KB 请求体限制。详见 [`auth-worker/README.md`](./auth-worker/README.md) |
| **Go 后端验签桥接** | `AUTH_MODE=cloudflare` 时不再注册本地邮箱密码接口，`Auth()` / `WSQueryAuth()` 校验微服务 JWT（ES256 公钥 `CF_AUTH_PUBLIC_KEY_PEM` / JWKS `CF_AUTH_JWKS_URL`，桌面端禁止 HS256 回退；`iss=weaveclip-auth`、`aud=weaveclip`、必须含 `exp`），按 `cf_sub` 查找本地用户，不存在时按邮箱关联已有账号或新建（`role` 仅接受 `demo` / `user`），再映射为本地 `user_id`；`APP_ENV=prod` 强制要求 `AUTH_MODE=cloudflare`。本地开发保持 `AUTH_MODE=local` 兼容旧登录 |
| **网页演示版 `VITE_WEB_DEMO=true`** | 官网登录后进入 `/app`：保留草稿箱、时间线编辑、预览、AI 对话演示与**轻量导出**（`utils/lightExport.ts`：Canvas 逐帧绘制 + MediaRecorder 录制 WebM，最长前 12 秒、带“WeaveClip 网页演示版”水印、不含音轨），顶部显示演示版提示条；真实素材上传、LLM / Whisper 与 FFmpeg 多封装渲染仍需 Go 后端 / 桌面端 |
| **桌面端** | **Tauri 2 外壳已就位**（`desktop/`）：窗口加载 `http://127.0.0.1:<port>`，Go 后端以 sidecar 单机模式运行（SQLite + 本地磁盘 + 进程内队列），随包分发 FFmpeg；`.github/workflows/desktop.yml` 在 macOS(Apple Silicon) / Windows(x64) / Linux(deb) 三平台自动构建安装包，`v*` 标签发布时自动附加到 GitHub Release；配置 Apple / Windows 证书 Secrets 后自动签名与公证（未配置则产出未签名包） |

部署密钥与步骤见 [`auth-worker/README.md`](./auth-worker/README.md)，需要准备的配置：

| 变量 | 位置 | 说明 |
| --- | --- | --- |
| `VITE_API_MODE` / `VITE_API_BASE_URL` | `web/.env.local` | `mock` 本地演示 / `real` 连接 Go 后端 |
| `VITE_AUTH_API_BASE` | `web/.env.local` | 认证微服务地址（本地 `http://localhost:8787`，线上为 Worker 域名） |
| `VITE_WEB_DEMO` | `web/.env.local` | `true` 开启网页演示版（强制演示数据 + 轻量 WebM 导出） |
| `JWT_PRIVATE_KEY` | Worker secret | **推荐**：`node scripts/gen-keys.mjs` 生成的 ES256 私钥；公钥配到 Go / 桌面端 `CF_AUTH_PUBLIC_KEY_PEM` |
| `JWT_SECRET` | Worker secret + Go 环境变量 | 仅 HS256 回退模式：两端一致，≥ 32 位随机串 |
| `APPLE_CLIENT_ID` | Worker `[vars]` + 前端构建变量可选 | Apple Sign in with Apple 的 Service ID（Web）；配置后 `/v1/auth/config` 的 `providers.apple=true`，登录页启用 Apple 按钮 |
| `WECHAT_APP_ID` / `WECHAT_APP_SECRET` | Worker `[vars]` / secret | 微信开放平台网站应用（扫码登录）；配置后 `providers.wechat=true`，回调域名为官网域名 |
| `STRIPE_SECRET_KEY` / `STRIPE_WEBHOOK_SECRET` | Go Server 环境变量 | 支付下单与 Webhook 验签；未配置时下单返回 503，Webhook 返回 503 |
| `STRIPE_API_BASE` / `BILLING_SUCCESS_URL` / `BILLING_CANCEL_URL` | Go Server 环境变量 | 可选。Stripe API 基地址（默认 `https://api.stripe.com`，可指向代理/沙箱）与支付完成/取消跳转地址（默认 `http://localhost:5173/app?billing=success|cancel`） |
| `METRICS_TOKEN` | Go Server 环境变量 | 可选。设置后访问 `/api/metrics` 需 `Authorization: Bearer <token>` 或 `?token=<token>` |
| `GOOGLE_CLIENT_ID` | Worker `[vars]` | Google OAuth Web Client ID（官网域名、`localhost:3000/4173` 加入 Authorized JavaScript origins） |
| `TURNSTILE_SITE_KEY` / `TURNSTILE_SECRET` | Worker `[vars]` / secret | Cloudflare Turnstile 人机验证 |
| `RESEND_API_KEY` / `RESEND_FROM` | Worker secrets | 邮箱验证码（`ENABLE_EMAIL_OTP=true` 后开放） |
| `ALLOWED_ORIGINS` / `APP_URL` | Worker `[vars]` | CORS 白名单与官网地址 |

```bash
# 认证微服务本地启动（详见 auth-worker/README.md）
cd auth-worker
npx wrangler d1 migrations apply weaveclip-auth --local
cp .dev.vars.example .dev.vars   # 填入 JWT_SECRET / GOOGLE_CLIENT_ID / TURNSTILE_* / RESEND_*
npx wrangler dev                 # http://localhost:8787

# 前端联调统一认证 + 网页演示版
cd web && echo "VITE_API_MODE=real
VITE_AUTH_API_BASE=http://localhost:8787
VITE_WEB_DEMO=true" > .env.local && pnpm dev
```

### 🧩 AI Agent Harness（对话编辑的工具调用与上下文工程）

`server/internal/harness/` 是对标现代 coding-agent harness（Codex / Claude Code / pi / grok-build 等）的 Go 实现，对话编辑 `/api/projects/:id/chat` 在配置了模型密钥后自动切换到该链路：

| 模块 | 文件 | 说明 |
| --- | --- | --- |
| 工具注册 | `tool.go` | `Tool` 接口（名称 / 描述 / JSON Schema / `Execute`）、`Registry`、`ToolFunc`，工具 panic 自动恢复为错误结果 |
| Agent 循环 | `agent.go` | 模型流式输出 → 解析 tool_calls → 顺序执行工具并回填 → 继续调用，直到无工具调用或 `MaxTurns`；事件：`agent_start / turn_start / text_delta / tool_execution_start|end / turn_end / agent_end / compaction / error` |
| 上下文工程 | `context.go` | 工具调用/结果配对归一化、工具输出按字节预算中间截断、token 估算超阈值时生成 handoff summary 压缩历史 |
| 模型适配 | `openai.go` / `anthropic.go` | 流式 tool calling（OpenAI `delta.tool_calls` 按 index 聚合；Anthropic `tool_use` + `input_json_delta`，`tool_result` 合并进 user 消息） |
| BYOK | `byok.go` | 用户自定义模型服务（`AI_PROVIDER` + `OPENAI_*` / `ANTHROPIC_*`，OpenAI 兼容任意 `base_url`），密钥只在本机使用 |
| 剪辑工具 | `service/chat_harness.go` | `timeline_get`、`assets_list`、`timeline_apply_operations`（复用 `ai.ApplyOperations` + 全量校验，非法操作不生效并返回原因） |

**代码来源**：harness 不是从零手搓——Agent 循环移植自 [earendil-works/pi](https://github.com/earendil-works/pi)（MIT），上下文归一化/压缩移植自 [openai/codex](https://github.com/openai/codex)（Apache-2.0），工具接口形态参考 [google/adk-go](https://github.com/google/adk-go)（Apache-2.0）。每个被移植文件头部均注明来源与许可证，完整清单与许可证全文见 [`THIRD_PARTY_NOTICES.md`](./THIRD_PARTY_NOTICES.md)。

### 🖥 单机 / 桌面端运行模式（Go 后端本地化）

桌面客户端把 Go 后端作为本地服务随安装包一起装到用户电脑（`127.0.0.1`），不依赖任何服务器端组件：

| 依赖 | 服务器模式 | 单机模式（`APP_ENV=desktop` 或 `DATABASE_DRIVER=sqlite`） |
| --- | --- | --- |
| 数据库 | PostgreSQL + 版本化 SQL 迁移 | **SQLite 单文件**（`DATABASE_SQLITE_PATH`，默认 `./data/weaveclip.db`），GORM AutoMigrate 建表，WAL + 单写连接 |
| 任务队列 | Redis + Asynq（独立 worker 进程） | **进程内队列**：`REDIS_ADDR` 为空时 server 直接内联执行分析 / 渲染任务，无需 worker |
| 对象存储 | MinIO / S3 预签名 | **本地磁盘**（`MOCK_STORAGE_DIR` 指向应用数据目录），MinIO 不可用时自动回退 |
| 身份认证 | `AUTH_MODE=cloudflare`，公钥验签 | 同样走 Cloudflare 统一认证，但**只内置公钥**（`CF_AUTH_PUBLIC_KEY_PEM`），`APP_ENV=desktop` 下禁止 HS256 回退 |
| AI 模型 | 服务器环境变量 | **用户自定义 API（BYOK）**：`GET/PUT /api/settings/ai` 保存 OpenAI 兼容 / Anthropic 的 `baseUrl` / `apiKey` / `model`，密钥只存本机 SQLite，接口返回时脱敏 |

```bash
# 本机以单机模式启动后端（无需 Docker / Postgres / Redis）
cd server && APP_ENV=desktop go run ./cmd/server
# 桌面端通过 sidecar 方式启动同一二进制，详见 desktop/README.md
```

在应用内配置模型：真实后端模式下，顶栏齿轮 →「AI 模型设置」（`web/src/components/AISettingsDialog.tsx`）填写 Provider / API Key / Base URL / 模型名，保存后**对话剪辑与 Agent 工具调用、一句话生成（`/generate`）、四幕大纲（`/ai/outline`）**立即使用该模型；OpenAI 兼容配置同时用于 **Whisper 语音转写**（生成前补转写与 `/analyze` 分析任务）。未配置 BYOK 的用户回退服务端环境变量（桌面单机无环境变量时回退启发式）。Key 仅发往本机 Go 服务，不写浏览器存储。

### 🚀 快速开始

> 要求：**Node.js 20+** 与 **pnpm 9**（仓库已通过 `packageManager: pnpm@9.15.9` 锁定版本，运行 `corepack enable` 即可）。

#### 方式 A：纯前端体验（30 秒跑通，无需后端）

默认就是 **Mock 模式**，所有时间轴交互、AI 织剪对话、修改单预览/应用/撤销、导出进度都可以在本地完整体验：

```bash
cd web
corepack enable
pnpm install --frozen-lockfile
pnpm dev
```

打开浏览器访问 `http://localhost:3000`（官网首页，Login 按钮进入 `/login`；Mock 模式下支持演示账号 / Google 回退一键登录），登录后进入 `/app`（工作台草稿箱），也可以直接访问 `/create`（创作引导）或 `/editor/demo-tokyo`（专业编辑器）。

内置了 16 张本地高清素材缩略图与东京旅行 Mock 工程，不依赖任何外网图床。

#### 方式 B：连接真实 Go 后端联调

```bash
# 1. 启动 PostgreSQL / Redis / MinIO / Go Server / Worker（首次会构建镜像）
docker compose up -d --build postgres redis minio server worker

# 2. 另开终端，以真实 API 模式启动 Vite 前端（/api 与 /ws 自动代理到 localhost:8080）
cd web
cp .env.example .env.local
# 将 .env.local 中的 VITE_API_MODE 改为 real
echo "VITE_API_MODE=real" > .env.local
pnpm install --frozen-lockfile
pnpm dev
```

也可以一键全栈启动：`docker compose up -d --build`，然后通过 Nginx 入口 `http://localhost` 访问。

真实模式已打通的主链路：
- **统一身份认证**：官网与软件本体共用 `/login`（Google 登录 + 演示账号一键登录，其他方式保留禁用）。默认远程模式由 Cloudflare Worker `auth-worker/` 签发 JWT（`VITE_AUTH_API_BASE`），Go 后端 `AUTH_MODE=cloudflare` 只验签并自动建立 / 关联本地用户；本地开发可保持 `AUTH_MODE=local`，此时 Go 保留旧的 `/api/auth/register`、`/api/auth/login` 邮箱密码链路。
- **创建与导入**：`/create` 真实调用 `POST /api/projects` 创建项目、预签名直传所选素材并 `confirm` 确认（有素材时自动触发 `/generate` 并把 `generationId` 存入会话）；编辑器左侧导入素材同样直传到当前项目。
- **四幕大纲真实生成**：`/create` 点击“生成大纲”调用鉴权接口 `POST /api/ai/outline`；配置 LLM Key 时返回模型生成的 4 幕标题、摘要、画面建议与时长分配，未配 Key 时返回由用户 prompt 推导的启发式四幕并明确标注 `source: "heuristic"`，接口报错如实展示不静默伪造。
- **一键生成进度与自动字幕/配乐**：`/generate` 接收 `aspectRatio`、`durationSec`、`autoCaption`、`autoMusic`；后端在生成前对缺失转写的音视频素材自动补齐 ASR（`Analysis.transcript` 落库，并作为上下文输入给规划模型），生成后按素材片段的 `trimIn` 与 `speed` 把时间线映射为不重叠的 `text` 字幕轨、按画幅设置画布尺寸，并在存在音频素材且开启自动配乐时添加低音量 BGM 轨。编辑器顶部实时展示生成状态，完成且用户未做手动改动时自动加载新时间线（若用户已手动编辑则提供一键“加载 AI 成片”按钮防覆盖）。
- **素材分析与预览台真实播放**：左侧 AI 面板“素材理解与语音字幕”模块可发起 `POST /analyze` 并轮询 `GET /analysis` 进度，展示镜头数、转写语句数与 Vision 高光时间戳，支持一键插入高光片段与把转写映射成字幕。预览台对音视频素材经 `GET /api/assets/:id/stream`（鉴权代理，规避容器内网 MinIO 地址不可达）拉流并用 `<video>` 按播放头、播放态、倍速同步解码播放，同时支持字幕、画中画与音频轨预览。
- **编辑与保存**：`/editor/:projectId` 从后端加载项目信息与最新时间线（无时间线时创建空白骨架而非示例片段）；编辑和应用 AI 修改单后 **1.5s 防抖自动保存**为后端新时间线版本，也可点击顶栏状态或按 `Ctrl/⌘+S` 立即保存。
- **AI 修改单确认后生效（真 token 流式 SSE）**：Real 模式下 AI 对话携带 `dryRun: true` 走 SSE 接口。后端直连 OpenAI `/chat/completions`（`stream: true`）或 Anthropic `/v1/messages`（`stream: true`）逐 token 读取推理流，用增量 JSON 字符串解析器实时提取 `message` 字段文字推给前端（不再等推理完再假分片，也不把原始 JSON 操作体刷给用户），完整 JSON 收齐后解析 `operations` 执行 dryRun 校验并下发 `result`；客户端断开连接会立即取消上游模型请求。
- **首页真实草稿箱**：Real 模式下首页调用 `GET /api/projects` 展示真实项目（封面占位、时长、画幅、更新时间），点击卡片进入对应 `/editor/:id`；“继续上次创作”指向最近更新的真实项目，并提供空草稿引导与加载失败重试。
- **导出真实成片与多封装下载**：导出前先保存最新时间线快照，按画布画幅换算精确像素尺寸（如 16:9 的 1080p → `1920x1080`，竖屏 → `1080x1920`），并把所选封装格式（`mp4` / `mov` / `webm`）与画质档位（`high` / `mid` / `low`）提交给 `POST /render`。完成后前端经 `GET /api/renders/:id/download` 带 JWT 代理下载对应扩展名的真实视频文件（如 `WeaveClip-12-9.webm`）。
- **保存不丢参数**：检查器的缩放、位置、旋转、不透明度、出入场动画、降噪、光流补帧、保持音调、色度键抠像（含抠像颜色）以及字幕样式（字号/颜色/位置/字体）全部写入 DSL `params` / `style` 落库并在重新加载时完整还原，不会保存后丢失。

#### 渲染编译器实际合成的要素

| 要素 | FFmpeg 实现 |
| --- | --- |
| 封装与编码 | `mp4`（libx264 + aac）、`mov`（libx264 + aac 256k）、`webm`（libvpx-vp9 + libopus）；`high`/`mid`/`low` 映射 CRF |
| 主视频轨 | 支持图片片段循环时长、源区间 `trim` 与倍速 `setpts`、相邻片段 `xfade` 转场（防注入白名单）、无转场硬切 concat、时间线空隙自动补黑场 |
| 画面参数 | 百分比亮度/对比度 → `eq` 量纲；缩放/位移/旋转叠到黑画布；主轨与画中画的不透明度 `colorchannelmixer=aa` 与色度键抠像 `chromakey` 均生效；`effectType` 氛围特效映射 `vivid`（提饱和）/`mono`（去色）/`vintage`（棕褐）；`params.interp` 开启运动补偿光流插帧 `minterpolate` |
| 出入场动画 | 淡入淡出 `fade`；上浮 = 黑画布 `overlay` 的 y 位移表达式随时间上移；渐显放大 = `scale` 逐帧（`eval=frame`）从 88% 放大到 100%，出场 100%→110% |
| 画中画与抠像 | 叠加全部非主视频轨片段（非只取第一条）：`scale`/`posX`/`posY`/`rotate`/`opacity` 控制几何与透明度，开启抠像时应用 `chromakey` 色度键 |
| 音频混音 | 主轨与画中画**原视频声** + 所有音频轨片段共同混音：`atempo`（保持音调）或 `asetrate`（变速变调）、`afftdn` 人声降噪、`volume` 音量、`adelay` 按时间线对齐，`amix` 后加 `alimiter` 防爆音 |
| 字幕烧录 | 生成带样式的 ASS 字幕（字号、颜色、顶部/居中/底部位置、字体），`style.animation` 支持 `fadeIn`（`\fad`）、`pop`（缩放回弹）、`typewriter`（逐字前缀事件），通过 libass 烧录；Docker 镜像内置 `font-noto-cjk` 与文泉驿字体，中文不乱码 |

#### 模型与对象存储环境变量

未配置任何模型 Key 时后端自动使用内置启发式 `MockLLM`，方便离线跑通流程。配置以下任一模型 Key 即切换为真实大模型（服务端与 Worker 均已装配）：

| 环境变量 | 说明 |
| --- | --- |
| `AI_PROVIDER` | 可选 `openai` / `anthropic` / `auto`（默认 `auto`：优先 Anthropic Key，其次 OpenAI Key） |
| `OPENAI_API_KEY` | OpenAI 兼容接口 Key；用于对话模型，同时在未安装本地 `whisper` CLI 时自动启用 Whisper API 语音转写 |
| `OPENAI_BASE_URL` / `OPENAI_MODEL` | 自定义兼容网关地址（默认 `https://api.openai.com/v1`）与模型名（默认 `gpt-4o-mini`） |
| `ANTHROPIC_API_KEY` | Anthropic Messages API Key，原生支持 SSE 流式 |
| `ANTHROPIC_BASE_URL` / `ANTHROPIC_MODEL` | 自定义 Anthropic 网关与模型名 |
| `STORAGE_PROVIDER` / `STORAGE_ENDPOINT` / `STORAGE_ACCESS_KEY` / `STORAGE_SECRET_KEY` / `STORAGE_BUCKET` / `STORAGE_SECURE` | 对象存储配置；`docker-compose.yml` 已为 server 与 worker 预置容器内直连 `minio:9000`，避免回退容器本地临时目录 |

### ⌨️ 编辑器快捷键

| 快捷键 / 操作 | 功能 |
| --- | --- |
| `Space` | 播放 / 暂停预览 |
| `Ctrl/⌘ + Z` | 撤销上一次剪辑（含 AI 修改单应用） |
| `Shift + Ctrl/⌘ + Z` / `Ctrl/⌘ + Y` | 重做 |
| `Ctrl/⌘ + B` | 在播放头分割片段 |
| `Delete` / `Backspace` | 删除选中片段并自动压实主轨 |
| 拖动片段 / 拖动左右边缘 | 移动片段位置（自动磁吸） / 修剪入出点 |
| 点击刻度尺或轨道空白处 | 移动播放头定位 |

### 📁 前端目录结构

```text
web/src/
├── components/
│   ├── base/             # BoardUI 原生组件（Button / ButtonLink / SocialButton / Input / Badge ...）
│   ├── auth/             # TurnstileWidget 人机验证
│   ├── ui/               # shadcn 风格基础组件（Button / Slider / Switch / Dialog ...）
│   ├── assistant/        # assistant-ui 织剪栏 + 修改单卡片 (data part 渲染器)
│   ├── editor/           # 左侧素材面板、预览舞台、参数检查器、导出抽屉（含轻量 WebM 导出）、品牌库
│   └── timeline/         # 多轨时间轴（拖拽 / 修剪 / 磁吸 / 播放头）
├── data/mockProject.ts   # 默认 VideoDSL、本地素材与草稿演示数据
├── hooks/useLightPageTheme.ts  # 官网 / 登录页浅色主题与 16px 基准字号
├── pages/                # Landing（官网）/ Login（统一认证）/ Home（/app 工作台）/ Create / Editor
├── services/             # Axios 服务层（api / asset / timeline / generate / auth / authWorker）
├── stores/editorStore.ts # Zustand + Immer 时间轴状态、撤销栈与修改单生命周期
├── styles/boardui/       # BoardUI theme / typography（Tailwind v4 tokens）
├── types/                # VideoDSL、Clip、13 种 EditingOperation 类型契约
├── utils/
│   ├── chatAdapter.ts    # assistant-ui ChatModelAdapter（Mock 流式 + Real API）
│   ├── aiMockPlan.ts     # 中英双语意图解析 → 原生 EditingOperation[]
│   ├── timelineOps.ts    # 剪辑纯函数（trim/split/delete/压实/磁吸）
│   ├── lightExport.ts    # 网页演示版 Canvas + MediaRecorder 轻量 WebM 导出
│   └── dslAdapter.ts     # 前后端 DSL 格式互转
└── locales/              # zh.json / en.json 中英双语资源

auth-worker/              # Cloudflare Worker + D1 统一身份认证微服务（详见其 README）
server/                   # Go Gin API + FFmpeg 渲染后端（AUTH_MODE=local|cloudflare）
```

### ✅ 测试与 CI 门禁

本地执行以下四条命令，与 `.github/workflows/ci.yml` 中的前端门禁**完全一致**：

```bash
cd web
pnpm install --frozen-lockfile
pnpm test:run
pnpm build
pnpm run check:i18n
pnpm run lint   # ESLint 9 扁平配置（typescript-eslint + react-hooks）
```

当前前端测试状态：**16 个测试文件、97 个用例**（模板服务、认证 provider 开关等新增用例由 CI 全量校验），构建与 `tsc -b` 严格类型检查、`check:i18n` 均在 CI 中执行。

认证微服务（`auth-worker/`）使用 Node 原生 strip-types 测试，共 25 个用例（含 Apple / 微信登录），由 `ci.yml` 的 `auth-worker` job 执行：

```bash
cd auth-worker
node --experimental-strip-types --test src/*.test.ts
```

后端在 `server/` 下运行门禁与真实出片测试：

```bash
go vet ./...
go test -race ./...
# 本机装有 ffmpeg / ffprobe 与中文字体时，开启真实 FFmpeg 端到端出片验证（画中画/图片/转场/抠像/混音/ASS 字幕/MOV/WebM）：
WEAVECLIP_FFMPEG_E2E=1 go test -v ./internal/render/...
```

### 🗺 Roadmap

- [x] 基础多轨时间线与 13 种 `EditingOperation` 契约
- [x] DSL → FFmpeg 渲染编译器（含字幕生成、转场防注入白名单）
- [x] 场景检测、可选 Whisper 转写与 Vision 抽帧分析链路
- [x] **UI 2.0 重构**：深色石墨视觉体系、assistant-ui 织剪栏、可预览/可撤销修改单、多轨交互时间轴
- [x] LLM 推理 token 级流式接入 `/chat` SSE（OpenAI / Anthropic 原生流式读取 + 增量提取 `message` 字段，请求上下文取消传播）
- [x] 画中画叠加合成、原声与多轨混音、带样式 ASS 字幕与 `mp4`/`mov`/`webm` 多封装导出
- [x] 检查器全部视觉/音频/变速/抠像参数真实落库并由 FFmpeg 渲染生效
- [x] 预览台接入真实 `<video>` 多轨同步解码播放（经 `/api/assets/:id/stream` 拉流，按 `trimIn`/`speed` 对齐播放头与倍速；光流补帧与跨轨转场逐帧混合仍以 FFmpeg 出片为准）
- [x] 创作页真实 LLM 四幕大纲、`/generate` 参数透传与 ASR 自动字幕/配乐轨、编辑器 `/generate` 进度追踪与完成自动刷新
- [x] 编辑器素材分析面板（高光一键插入、转写一键上字幕）、导出 WebSocket 实时进度与登录页注册入口
- [x] **官网首页 Landing**（仿 ai4picture 视觉、BoardUI 免费组件、中英双语）、浅色统一登录页（Google 仅开放 + 演示账号一键登录 + 其他入口保留禁用）
- [x] **Cloudflare Worker + D1 统一身份认证微服务**（Google JWKS 验签、Turnstile、Resend 邮箱验证码、D1 限流、refresh 轮换）与 Go 后端 `AUTH_MODE=cloudflare` 验签桥接
- [x] **网页演示版**（`VITE_WEB_DEMO`：基础演示功能 + Canvas 轻量 WebM 导出，≤12s 带水印）
- [x] 桌面端：Tauri 2 外壳 + Go sidecar + FFmpeg 随包（`desktop/`）
- [x] 桌面安装包 CI 自动构建（`desktop.yml`：macOS / Windows / Linux 三平台，签名与公证由可选 Secrets 驱动，`v*` 标签自动发布 Release）
- [x] Apple / 微信登录接口与前端接线（配置 Worker 密钥后启用；邮箱验证码接口 `ENABLE_EMAIL_OTP=true` 可启用，前端入口保留禁用）
- [x] 云端模板 API（`/api/templates` + 首页接入）与支付后端（Stripe Checkout 下单 / Webhook 履约 / 订阅与订单查询）
- [x] 可观测性：`/api/metrics`（Prometheus 文本）+ 队列深度统计 + `asynqmon` 面板 + 120 片段编译基准 / 100 图片段 e2e 压测
- [x] 自动响度均衡（LUFS）、多机位对齐与智能踩点混剪（渲染默认 -14 LUFS `loudnorm`；分析写入 beats / multicam 偏移；生成时按节奏点吸附切点）
- [ ] 自定义滤镜 / 转场插件与模板社区协作（模板分享、排行榜）
- [ ] 定价页前端 UI（支付后端已就绪，UI 2.0 暂未提供套餐购买入口）

### 🤝 贡献与协议

欢迎提交 Issue 与 Pull Request！提交前请阅读 [AGENTS.md](./AGENTS.md)（前端新栈与双强调色语义约定）与 [CONTRIBUTING.md](./CONTRIBUTING.md)，提交信息建议遵循 Conventional Commits。

- 开源协议：[MIT License](./LICENSE)
- 内置演示缩略图来源于 [Unsplash](https://unsplash.com/)（已本地化至 `web/public/samples/`，仅作演示用途）。
