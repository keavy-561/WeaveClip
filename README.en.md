<div align="center">
  <img src="doc/images/logo.svg" width="88" height="88" alt="WeaveClip Logo" />
  <h1>WeaveClip</h1>
  <p><strong>Talk to your footage. Get the video you mean.</strong></p>
  <p><em>对着你的素材说话，得到你想要的视频</em></p>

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
    <a href="./README.md"><strong>简体中文</strong></a> · <strong>English</strong>
  </p>
</div>

---

**WeaveClip** is an **AI-native video editing workspace**. Its five-zone professional layout benchmarks CapCut Pro (Jianying), but the soul is different: **AI is not a black-box auto-editor — it is your editing co-pilot**. Every conversation produces an **Edit Proposal** that you can **preview, apply and undo**; nothing lands on the real timeline until you confirm it.

> All screenshots below come from the real running frontend, not static mock-ups.

![WeaveClip Pro Editor](doc/images/ui-editor.jpg)

### 🎨 Interface Preview (UI 2.0)

| Home & Drafts | AI Creation Brief |
| :---: | :---: |
| <img src="doc/images/ui-home.jpg" alt="Home and drafts" width="480" /> | <img src="doc/images/ui-create.jpg" alt="AI creation brief" width="480" /> |
| **Weave AI chat & multi-track timeline** | **Slide-out export drawer** |
| <img src="doc/images/ui-editor.jpg" alt="Pro editor with an edit proposal" width="480" /> | <img src="doc/images/ui-export.jpg" alt="Export drawer" width="480" /> |

<details>
  <summary>View the visual design system board (Deep Graphite + Weave Teal / AI Violet tokens)</summary>
  <br />
  <img src="doc/images/ui-design-system.jpg" alt="Design system and components" width="960" />
</details>

### 🧭 Two-accent language: tell manual edits from AI at a glance

| Color | Token | Meaning |
| --- | --- | --- |
| **Weave Teal `#2DD4BF`** | `weave-teal` | **Manual actions**: selected clip border, playhead, primary buttons, applied state |
| **AI Violet `#8B7CFF`** | `weave-ai` | **AI semantics**: Weave AI chat entry, proposal cards, pending previews, quick prompts |
| **Deep Graphite layers** | `weave-bg #131417` / `weave-panel #1B1C20` / `weave-elev #24262B` | High-density professional tool surfaces; timecodes aligned in `JetBrains Mono` |

### 🔥 Core Capabilities

| Module | Status | Notes |
| --- | --- | --- |
| **AI co-pilot (assistant-ui)** | ✅ Mock + Real | Built on `@assistant-ui/react` primitives and a custom `ChatModelAdapter`; in real mode streams non-persisting suggestions over `/chat` SSE with `dryRun: true` and applies them only after confirmation |
| **Proposal preview / apply / undo** | ✅ Complete loop | Preview highlights affected clips without touching the formal DSL; applying emits native `EditingOperation`s and supports one-click revert or `Ctrl/⌘Z` |
| **Five-zone pro editor** | ✅ Usable | Top bar (undo/redo, snapping, Brand Kit, export) · 9 left tool panels · 16:9 / 9:16 / 1:1 preview stage (rAF playback clock, subtitle/PiP overlays) · 5-tab inspector |
| **Multi-track timeline** | ✅ Full interaction | T1 captions / V2 picture-in-picture / V1 main video / A1 music; pointer drag, edge trimming, magnetic snapping, playhead click/drag, auto-compacting delete |
| **Home / Drafts & AI creation brief** | ✅ Usable | Draft search and filters, one-sentence brief straight into creation, 4-scene storyboard outline, aspect ratio / tone / auto-caption toggles |
| **Brand Kit** | ✅ Usable | Custom brand color written live into the Tailwind v4 CSS token `--color-weave-teal` |
| **Export drawer** | ✅ Frontend / Mock loop | Parameters map to `POST /api/projects/:id/render` (format / resolution / fps / bitrate tier); Mock mode demos progress and preview-frame download |
| **Go editing & render backend** | ✅ Available | DSL → FFmpeg `filter_complex` compilation as pure functions (xfade allow-list against injection, SRT subtitles), scene detection with optional Whisper/Vision frame analysis, Asynq queue with WebSocket progress |

### 🛠 Frontend Stack

| Area | Choice | Why |
| --- | --- | --- |
| AI chat & primitives | **assistant-ui 0.16** (`@assistant-ui/react`) | `ThreadPrimitive` / `MessagePrimitive` / `ComposerPrimitive` / `ThreadPrimitive.Suggestion` out of the box; custom `ChatModelAdapter` supports streaming and `data` parts — no hand-rolled chat state machine |
| Component base | **Radix UI + shadcn-style primitives** | Unstyled accessible foundations (Slider, Switch, Dialog, Slot) with visuals fully under our control — no admin-dashboard look |
| Styling | **Tailwind CSS v4** (`@tailwindcss/vite`) | `@theme` tokens drive the deep graphite palette and live brand-color switching, without global SCSS injection |
| Editor state | **Zustand 5 + Immer 10** | Fast partial subscriptions + immutable snapshot undo/redo stack; drags and slider scrubbing collapse into a single undo entry via transient transactions |
| Framework & build | **React 18.3 · TypeScript 5.6 · Vite 6** | Matches assistant-ui `peerDependencies` (React 18/19) and keeps upgrade cost low |
| Data & i18n | **TanStack Query 5 · Axios · i18next** | Server-state caching decoupled from requests; `zh.json` / `en.json` strictly validated by the CI `check:i18n` gate |
| Testing | **Vitest 4 · Testing Library · jsdom** | 20 tests covering timeline pure functions, store undo, AI intent parsing, a real assistant-ui streaming apply-proposal flow and multi-page interactions |

### 🏗 Architecture

```mermaid
flowchart LR
    subgraph Web["React 18 + TypeScript Frontend"]
      UI["Tailwind v4 + Radix UI components"] --> Store["Zustand + Immer editor state / undo stack"]
      AI["assistant-ui Thread / Composer"] --> Adapter["Custom ChatModelAdapter"]
      Adapter --> Store
      AI --> Proposal["Edit Proposal card (data part)"]
      Proposal --> Store
    end

    Store -->|"REST /api"| API["Go Gin API Server"]
    Adapter -->|"POST /chat · Mock or Real"| API
    API --> DB[("PostgreSQL")]
    API --> OBJ[("MinIO Object Storage")]
    API --> Queue["Redis / Asynq Task Queue"]
    Queue --> Worker["Go Worker + FFmpeg compiler<br/>Scene detection / Whisper ASR / Vision"]
    Worker -->|"WebSocket progress /ws"| Web
```

### 🚀 Quick Start

> Requires **Node.js 20+** and **pnpm 9** (pinned via `packageManager: pnpm@9.15.9`; just run `corepack enable`).

#### Option A: Frontend only (30 seconds, no backend)

**Mock mode is the default.** Every timeline interaction, Weave AI conversation, proposal preview/apply/undo and the export progress can be experienced locally:

```bash
cd web
corepack enable
pnpm install --frozen-lockfile
pnpm dev
```

Open `http://localhost:3000` (home), `/create` (creation brief) or `/editor/demo-tokyo` (pro editor, loaded by default).

16 local high-resolution sample thumbnails and a Tokyo-trip demo project are bundled — no external image hosting required.

#### Option B: With the real Go backend

```bash
# 1. Start PostgreSQL / Redis / MinIO / Go Server / Worker (images are built on first run)
docker compose up -d --build postgres redis minio server worker

# 2. In another terminal, start the Vite frontend in real-API mode (/api and /ws proxy to localhost:8080)
cd web
cp .env.example .env.local
# Set VITE_API_MODE to real in .env.local
echo "VITE_API_MODE=real" > .env.local
pnpm install --frozen-lockfile
pnpm dev
```

Or start the whole stack at once with `docker compose up -d --build` and visit `http://localhost` through the Nginx entry.

End-to-end flows enabled in real mode:
- **Login**: `/login` calls `POST /api/auth/login` for a real JWT and surfaces backend errors (never writes a fake token).
- **Create & import**: `/create` calls `POST /api/projects`, uploads chosen media via presigned URLs + `confirm` (and triggers `/generate` when assets exist). Imports inside the editor's left library upload straight to the current project.
- **Edit & save**: `/editor/:projectId` loads the project's metadata and latest timeline from the backend (or an empty skeleton for new projects — never demo clips). Local edits and applied proposals auto-save with a 1.5s debounce as new timeline versions, or save immediately via the top-bar status / `Ctrl/⌘+S`.
- **Confirm-first AI proposals (SSE streaming)**: real-mode chat sends `dryRun: true` over SSE (`status` / `delta` / `result` / `done` events with progressive text rendering, and automatic JSON fallback if a proxy strips SSE). The server validates without persisting; operations are saved only after the user previews and applies the proposal.
- **Real home drafts**: in real mode the home page calls `GET /api/projects` and renders real projects (duration, aspect ratio, updated time), opening `/editor/:id` on click. The “continue” banner opens the most recently updated project, with empty-state CTA and retry on error.
- **Real export & reliable download**: export saves the latest timeline snapshot first, converts the chosen quality tier and canvas aspect ratio into exact even pixel dimensions (e.g. `1920x1080` for 16:9, `1080x1920` for 9:16), locks `mp4` to match the H.264 encoder, and polls `POST /render`. Finished renders are downloaded via a JWT-authenticated backend proxy stream `GET /api/renders/:id/download` (avoiding unreachable internal MinIO URLs and CORS issues). The compiler selects the main video track (not PiP) and maps percentage brightness/contrast to FFmpeg `eq` ranges.

### ⌨️ Editor Shortcuts

| Shortcut / Gesture | Action |
| --- | --- |
| `Space` | Play / pause preview |
| `Ctrl/⌘ + Z` | Undo the last edit (including applied AI proposals) |
| `Shift + Ctrl/⌘ + Z` / `Ctrl/⌘ + Y` | Redo |
| `Ctrl/⌘ + B` | Split clip at playhead |
| `Delete` / `Backspace` | Delete selected clip and auto-compact the main track |
| Drag clip / drag edge handles | Move clip (magnetic snapping) / trim in & out points |
| Click ruler or empty track area | Move playhead |

### 📁 Frontend Directory

```text
web/src/
├── components/
│   ├── ui/               # shadcn-style primitives (Button / Slider / Switch / Dialog ...)
│   ├── assistant/        # assistant-ui Weave chat + proposal card (data part renderer)
│   ├── editor/           # Left library, preview stage, inspector, export drawer, Brand Kit
│   └── timeline/         # Multi-track timeline (drag / trim / snap / playhead)
├── data/mockProject.ts   # Default VideoDSL, local samples and demo drafts
├── pages/                # Home / Create / Editor / Login
├── services/             # Axios service layer (api / asset / timeline / generate / auth)
├── stores/editorStore.ts # Zustand + Immer timeline state, undo stack, proposal lifecycle
├── types/                # VideoDSL, Clip, 12 EditingOperation type contracts
├── utils/
│   ├── chatAdapter.ts    # assistant-ui ChatModelAdapter (Mock streaming + Real API)
│   ├── aiMockPlan.ts     # zh/en intent parsing → native EditingOperation[]
│   ├── timelineOps.ts    # Editing pure functions (trim/split/delete/compact/snap)
│   └── dslAdapter.ts     # Frontend ↔ backend DSL conversion
└── locales/              # zh.json / en.json bilingual resources
```

### ✅ Tests & CI Gates

Run these four commands locally — they are **identical** to the frontend gates in `.github/workflows/ci.yml`:

```bash
cd web
pnpm install --frozen-lockfile
pnpm test:run
pnpm build
pnpm run check:i18n
```

Current status: **6 test files, 20 tests passing**; build with strict `tsc -b` type-checking and `check:i18n` pass. For the backend, run `go build ./...` and `go test ./...` under `server/`.

### 🗺 Roadmap

- [x] Basic multi-track timeline and the 12 `EditingOperation` contract
- [x] DSL → FFmpeg render compiler (subtitle generation, transition injection allow-list)
- [x] Scene detection, optional Whisper transcription and Vision frame analysis pipeline
- [x] **UI 2.0 redesign**: deep graphite visual system, assistant-ui co-pilot, previewable/undoable proposals, interactive multi-track timeline
- [ ] Token-level LLM streaming inside `/chat` SSE (the endpoint already streams `delta`/`result`/`done` over SSE with progressive UI rendering, chunked after model completion)
- [ ] PiP overlay compositing and `mov`/`webm` container outputs (current render compiles the main video track + SRT subtitles + background music to MP4)
- [ ] `<video>` multi-source synced decoding or WebCodecs frame-accurate preview (currently keyframe preview)
- [ ] Automatic loudness normalization (LUFS), multi-cam alignment and beat-synced auto cuts
- [ ] Custom filter/transition plugins and cloud template collaboration

### 🤝 Contributing & License

Issues and pull requests are welcome! Before contributing, please read [AGENTS.md](./AGENTS.md) (frontend stack and two-accent color conventions) and [CONTRIBUTING.md](./CONTRIBUTING.md). Commit messages should follow Conventional Commits.

- License: [MIT License](./LICENSE)
- Bundled demo thumbnails come from [Unsplash](https://unsplash.com/) (localized under `web/public/samples/`, for demonstration only).
