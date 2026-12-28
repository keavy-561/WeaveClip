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
    <strong><a href="#zh">中文说明</a></strong> · <strong><a href="#en">English</a></strong>
  </p>
</div>

---

<h2 id="zh">✨ 中文说明</h2>

WeaveClip（织影）是一个 **AI Native 视频剪辑工作台**。专业五区布局的对标对象是剪映专业版，但灵魂不同：**AI 不做黑盒替剪，而是你的剪辑副驾**。每次对话生成的都是一份**可预览、可应用、可撤销的“剪辑修改单”**——你确认之后，它才落到正式时间线上。

> 以下截图全部来自本次重构后真实前端（`feat/ui-redesign` 分支）运行画面，非纯静态设计稿。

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
| **AI 织剪副驾（assistant-ui）** | ✅ 前端完整落地 | 基于 `@assistant-ui/react` 原语与自定义 `ChatModelAdapter`；流式文本 + `data` message part 渲染修改单卡片 |
| **修改单预览 / 应用 / 撤销** | ✅ 闭环可用 | 预览时时间轴高亮受影响片段而不改动正式 DSL；应用后生成原生 `EditingOperation`，支持一键回退本次修改或 `Ctrl/⌘Z` |
| **五区专业编辑器** | ✅ 可用 | 顶栏（撤销/重做/磁吸/品牌库/导出）· 左侧 9 类工具面板 · 16:9 / 9:16 / 1:1 预览台（rAF 时钟播放、字幕/PiP 叠加）· 右侧五 Tab 参数检查器 |
| **多轨时间轴** | ✅ 交互完整 | T1 字幕 / V2 画中画 / V1 主视频 / A1 配乐；Pointer 拖拽移动、左右边缘修剪、相邻边缘磁吸、播放头点击/拖动定位、删除自动压实 |
| **首页 / 草稿箱 & AI 创作引导** | ✅ 可用 | 草稿搜索与筛选、一句话需求直通创作页、4 幕叙事大纲预览、画幅/风格/自动字幕开关 |
| **品牌库** | ✅ 可用 | 自定义品牌色实时写入 Tailwind v4 CSS Token `--color-weave-teal` |
| **导出抽屉** | ✅ 前端 / Mock 闭环 | 参数映射 `POST /api/projects/:id/render`（格式 / 分辨率 / 帧率 / 码率档位），Mock 下演示进度与预览帧下载 |
| **Go 剪辑与渲染后端** | ✅ 已具备 | DSL → FFmpeg `filter_complex` 纯函数编译（含 xfade 白名单防注入、SRT 字幕）、场景检测 + 可选 Whisper/Vision 抽帧分析、Asynq 队列与 WebSocket 进度 |

### 🛠 前端技术栈

| 领域 | 选型 | 为什么选它 |
| --- | --- | --- |
| AI 对话与组件原语 | **assistant-ui 0.16** (`@assistant-ui/react`) | `ThreadPrimitive` / `MessagePrimitive` / `ComposerPrimitive` / `ThreadPrimitive.Suggestion` 开箱即用，自定义 `ChatModelAdapter` 支持流式与 `data` part，无需手搓聊天状态机 |
| UI 组件底座 | **Radix UI + shadcn 风格原子组件** | 无样式可访问性底座（Slider、Switch、Dialog、Slot），视觉完全由我们掌控，摆脱后台味 |
| 样式体系 | **Tailwind CSS v4** (`@tailwindcss/vite`) | `@theme` Token 驱动深色石墨色板与品牌色动态切换，无 SCSS 全局注入负担 |
| 编辑器状态 | **Zustand 5 + Immer 10** | 高性能局部订阅 + 不可变快照撤销/重做栈；拖拽/滑杆使用瞬态事务合并成单次撤销 |
| 构建与框架 | **React 18.3 · TypeScript 5.6 · Vite 6** | 与 assistant-ui `peerDependencies`（React 18/19）完美兼容，保持低升级成本 |
| 数据与多语言 | **TanStack Query 5 · Axios · i18next** | 服务端状态缓存与请求解耦；`zh.json` / `en.json` 双语由 CI `check:i18n` 强校验 |
| 测试 | **Vitest 4 · Testing Library · jsdom** | 20 个用例覆盖剪辑纯函数、Store 撤销、AI 意图解析、assistant-ui 真实流式应用修改单与多页面交互 |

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
├── types/                # VideoDSL、Clip、12 种 EditingOperation 类型契约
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

当前测试状态：**6 个测试文件、20 个用例全部通过**，构建与 `tsc -b` 严格类型检查、`check:i18n` 均通过。后端在 `server/` 下可运行 `go build ./...` 与 `go test ./...`。

### 🗺 Roadmap

- [x] 基础多轨时间线与 12 种 `EditingOperation` 契约
- [x] DSL → FFmpeg 渲染编译器（含字幕生成、转场防注入白名单）
- [x] 场景检测、可选 Whisper 转写与 Vision 抽帧分析链路
- [x] **UI 2.0 重构**：深色石墨视觉体系、assistant-ui 织剪栏、可预览/可撤销修改单、多轨交互时间轴
- [ ] `/chat` 接口升级 Gin SSE 真流式输出 + 工具调用事件（当前前端已支持流式渲染，Mock 本地流式，Real 接口暂为单次返回）
- [ ] 预览阶段接入 `<video>` 多源同步解码或 WebCodecs 帧精确渲染（当前以片段关键帧预览为主）
- [ ] 自动响度均衡（LUFS）、多机位对齐与智能踩点混剪
- [ ] 自定义滤镜/转场插件与云端模板协作

### 🤝 贡献与协议

欢迎提交 Issue 与 Pull Request！提交前请阅读 [AGENTS.md](./AGENTS.md)（前端新栈与双强调色语义约定）与 [CONTRIBUTING.md](./CONTRIBUTING.md)，提交信息建议遵循 Conventional Commits。

- 开源协议：[MIT License](./LICENSE)
- 内置演示缩略图来源于 [Unsplash](https://unsplash.com/)（已本地化至 `web/public/samples/`，仅作演示用途）。

---

<h2 id="en">🇬🇧 English</h2>

**WeaveClip** is an **AI-native video editing workspace** whose layout benchmark is CapCut Pro (Jianying) — five-zone dark editor, multi-track timeline, asset library and inspector — with a fundamentally different AI philosophy: **AI is a co-pilot, not a black-box auto-editor**.

Every AI suggestion arrives as an **Edit Proposal (剪辑修改单)** that you can **preview on the timeline, apply explicitly, and undo in one click**.

![WeaveClip Pro Editor](doc/images/ui-editor.jpg)

### Why this UI & stack?

- **Two-accent visual language**: **Weave Teal `#2DD4BF`** = manual actions (selection, playhead, primary buttons, applied state); **AI Violet `#8B7CFF`** = AI semantics (Weave AI chat, edit proposals, ghost preview ranges). Built on **Deep Graphite** surfaces (`#131417` / `#1B1C20` / `#24262B`).
- **assistant-ui (`@assistant-ui/react`)**: chat primitives (`ThreadPrimitive`, `MessagePrimitive`, `ComposerPrimitive`, `ThreadPrimitive.Suggestion`) powered by a custom `ChatModelAdapter` — streaming text plus typed `data` message parts (`timeline-proposal`) rendering interactive proposal cards.
- **Tailwind CSS v4 + shadcn-style Radix UI**: no Semi Design, no legacy admin look; brand color updates propagate live through Tailwind v4 CSS custom properties.
- **Zustand + Immer**: transactional undo/redo snapshots; dragging and slider scrubbing collapse into a single undo entry.
- **Native `EditingOperation` contract**: AI edits reuse the exact 12-operation union (`trim`, `delete`, `split`, `change_speed`, `add_caption`, `change_music`, …) expected by the Go backend's `VideoDSL` compiler.

### Pages & Features

| Route | What you can do |
| --- | --- |
| `/` | Hero AI prompt bar, draft library (search, All / Recent / AI-assisted filters), continue-last-session banner, template shortcuts |
| `/create` | Conversational brief, visual tone, aspect ratio (`16:9` / `9:16` / `1:1`), target length, auto captions / beat-sync toggles, 4-scene storyboard outline |
| `/editor/:projectId` | Full 5-zone editor: 9 tool tabs on the left, rAF playback preview with live subtitles & PiP, AI Weave chat with proposal cards in the center-right, 5-tab inspector, full-width 4-track timeline, slide-out export drawer and Brand Kit modal |
| `/login` | Clean dark login page with pre-filled demo account (`demo@weaveclip.dev` / `demo1234`) |

### Quick Start

Requires **Node.js 20+** and **pnpm 9** (`corepack enable`).

**A. Frontend-only Mock mode (default, zero backend required):**

```bash
cd web
corepack enable
pnpm install --frozen-lockfile
pnpm dev
```

Open `http://localhost:3000` — Mock mode runs the full assistant-ui streaming chat adapter, proposal preview/apply/revert, timeline drag/trim/snap, and export drawer progress locally.

**B. With the real Go backend:**

```bash
docker compose up -d --build postgres redis minio server worker

cd web
echo "VITE_API_MODE=real" > .env.local
pnpm install --frozen-lockfile
pnpm dev   # Vite proxies /api and /ws to http://localhost:8080
```

When `VITE_API_MODE=real`, `chatAdapter.ts` calls `POST /api/projects/:id/chat` directly and wraps returned `operations` into the same proposal card UI. Export settings map to `POST /api/projects/:id/render`.

### Keyboard Shortcuts

`Space` Play/Pause · `Ctrl/Cmd+Z` Undo · `Shift+Ctrl/Cmd+Z` Redo · `Ctrl/Cmd+B` Split at playhead · `Delete` Delete clip (auto-compacts V1) · Drag clips / edge handles to move or trim with magnetic snapping.

### Tests & CI Checks

Identical to the GitHub Actions frontend gate (`pnpm` 9, Node 20):

```bash
cd web
pnpm install --frozen-lockfile
pnpm test:run
pnpm build
pnpm run check:i18n
```

**6 test files / 20 tests passing**, including a real assistant-ui runtime integration test that streams a proposal via `ChatModelAdapter`, renders the proposal card, previews without mutating the formal DSL, and applies it to the timeline.

### Roadmap

- [x] 12-operation DSL & FFmpeg compiler, scene detection, ASR/Vision pipeline
- [x] UI 2.0: Deep Graphite + Teal/Violet tokens, assistant-ui co-pilot, reversible proposals, interactive timeline
- [ ] Gin SSE streaming for `/chat` and tool-call events (UI already supports streaming; Mock streams locally, real HTTP call is single-shot today)
- [ ] Multi-source `<video>` sync / WebCodecs frame-accurate preview (currently keyframe preview)
- [ ] LUFS loudness normalization, multi-cam alignment and plugin marketplace

### License

Released under the [MIT License](./LICENSE). Demo thumbnails are from [Unsplash](https://unsplash.com/) and bundled locally under `web/public/samples/`.
