<div align="center">
  <img src="doc/images/logo.svg" width="88" height="88" alt="WeaveClip Logo" />
  <h1>WeaveClip · 织影</h1>
  <p><strong>对着你的素材说话，得到你想要的视频</strong></p>
  <p><em>Talk to your footage. Get the video you mean.</em></p>

  <p>
    <a href="https://github.com/keavy-561/WeaveClip/actions/workflows/ci.yml"><img src="https://github.com/keavy-561/WeaveClip/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
    <img src="https://img.shields.io/badge/React-18.3-61DAFB?logo=react&logoColor=black" alt="React 18" />
    <img src="https://img.shields.io/badge/TypeScript-5.6-3178C6?logo=typescript&logoColor=white" alt="TypeScript 5.6" />
    <img src="https://img.shields.io/badge/assistant--ui-0.16-8B7CFF" alt="assistant-ui" />
    <img src="https://img.shields.io/badge/Tailwind_CSS-v4-38BDF8?logo=tailwindcss&logoColor=white" alt="Tailwind CSS v4" />
    <img src="https://img.shields.io/badge/Go-1.23+-00ADD8?logo=go&logoColor=white" alt="Go" />
    <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-green.svg" alt="MIT License" /></a>
  </p>

  <p>
    <strong>简体中文</strong> · <a href="./README.en.md"><strong>English</strong></a>
  </p>
</div>

---

WeaveClip（织影）是一个 **AI Native 视频剪辑工作台**。专业五区布局的对标对象是剪映专业版，但灵魂不同：**AI 不做黑盒替剪，而是你的剪辑副驾**。每次对话生成的都是一份**可预览、可应用、可撤销的“剪辑修改单”**——你确认之后，它才落到正式时间线上。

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
| UI 组件底座 | **Radix UI + shadcn 风格原子组件** | 无样式可访问性底座（Slider、Switch、Dialog、Slot），视觉完全由我们掌控，摆脱后台味 |
| 样式体系 | **Tailwind CSS v4** (`@tailwindcss/vite`) | `@theme` Token 驱动深色石墨色板与品牌色动态切换，无 SCSS 全局注入负担 |
| 编辑器状态 | **Zustand 5 + Immer 10** | 高性能局部订阅 + 不可变快照撤销/重做栈；拖拽/滑杆使用瞬态事务合并成单次撤销 |
| 构建与框架 | **React 18.3 · TypeScript 5.6 · Vite 6** | 与 assistant-ui `peerDependencies`（React 18/19）完美兼容，保持低升级成本 |
| 数据与多语言 | **TanStack Query 5 · Axios · i18next** | 服务端状态缓存与请求解耦；`zh.json` / `en.json` 双语由 CI `check:i18n` 强校验 |
| 测试 | **Vitest 4 · Testing Library · jsdom** | 51 个用例覆盖剪辑纯函数、Store 撤销、AI 意图解析、assistant-ui 真实流式应用修改单与多页面交互 |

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

打开浏览器访问 `http://localhost:3000`（首页）、`/create`（创作引导）或 `/editor/demo-tokyo`（专业编辑器，默认直接进入）。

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
- **登录 / 注册**：`/login` 提供密码登录与创建新账号双 Tab；登录调用 `POST /api/auth/login` 获取真实 JWT，注册调用 `POST /api/auth/register` 成功后自动登录换取 JWT（失败展示后端错误，不写入假 token）。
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
| 画面参数 | 百分比亮度/对比度 → `eq` 量纲；缩放/位移/旋转叠到黑画布；`params.interp` 开启运动补偿光流插帧 `minterpolate` |
| 画中画与抠像 | 叠加全部非主视频轨片段（非只取第一条）：`scale`/`posX`/`posY`/`rotate`/`opacity` 控制几何与透明度，开启抠像时应用 `chromakey` 色度键 |
| 音频混音 | 主轨与画中画**原视频声** + 所有音频轨片段共同混音：`atempo`（保持音调）或 `asetrate`（变速变调）、`afftdn` 人声降噪、`volume` 音量、`adelay` 按时间线对齐，`amix` 后加 `alimiter` 防爆音 |
| 字幕烧录 | 生成带样式的 ASS 字幕（字号、颜色、顶部/居中/底部位置、字体），通过 libass 烧录；Docker 镜像内置 `font-noto-cjk` 与文泉驿字体，中文不乱码 |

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
│   ├── ui/               # shadcn 风格基础组件（Button / Slider / Switch / Dialog ...）
│   ├── assistant/        # assistant-ui 织剪栏 + 修改单卡片 (data part 渲染器)
│   ├── editor/           # 左侧素材面板、预览舞台、参数检查器、导出抽屉、品牌库
│   └── timeline/         # 多轨时间轴（拖拽 / 修剪 / 磁吸 / 播放头）
├── data/mockProject.ts   # 默认 VideoDSL、本地素材与草稿演示数据
├── pages/                # Home / Create / Editor / Login
├── services/             # Axios 服务层（api / asset / timeline / generate / auth）
├── stores/editorStore.ts # Zustand + Immer 时间轴状态、撤销栈与修改单生命周期
├── types/                # VideoDSL、Clip、13 种 EditingOperation 类型契约
├── utils/
│   ├── chatAdapter.ts    # assistant-ui ChatModelAdapter（Mock 流式 + Real API）
│   ├── aiMockPlan.ts     # 中英双语意图解析 → 原生 EditingOperation[]
│   ├── timelineOps.ts    # 剪辑纯函数（trim/split/delete/压实/磁吸）
│   └── dslAdapter.ts     # 前后端 DSL 格式互转
└── locales/              # zh.json / en.json 中英双语资源
```

### ✅ 测试与 CI 门禁

本地执行以下四条命令，与 `.github/workflows/ci.yml` 中的前端门禁**完全一致**：

```bash
cd web
pnpm install --frozen-lockfile
pnpm test:run
pnpm build
pnpm run check:i18n
```

当前前端测试状态：**12 个测试文件、61 个用例全部通过**，构建与 `tsc -b` 严格类型检查、`check:i18n` 均通过。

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
- [ ] 自动响度均衡（LUFS）、多机位对齐与智能踩点混剪
- [ ] 自定义滤镜/转场插件与云端模板协作

### 🤝 贡献与协议

欢迎提交 Issue 与 Pull Request！提交前请阅读 [AGENTS.md](./AGENTS.md)（前端新栈与双强调色语义约定）与 [CONTRIBUTING.md](./CONTRIBUTING.md)，提交信息建议遵循 Conventional Commits。

- 开源协议：[MIT License](./LICENSE)
- 内置演示缩略图来源于 [Unsplash](https://unsplash.com/)（已本地化至 `web/public/samples/`，仅作演示用途）。
