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
| **AI co-pilot (assistant-ui)** | ✅ True token streaming | Built on `@assistant-ui/react` and a custom `ChatModelAdapter`; real mode streams tokens directly from OpenAI or Anthropic and incrementally extracts the natural-language `message` field over SSE, persisting only after proposal confirmation |
| **Proposal preview / apply / undo** | ✅ Complete loop | Preview highlights affected clips without touching the formal DSL; applying emits native `EditingOperation`s and supports one-click revert or `Ctrl/⌘Z` |
| **Five-zone pro editor** | ✅ Usable | Top bar (undo/redo, snapping, Brand Kit, export) · 9 left tool panels · 16:9 / 9:16 / 1:1 preview stage (rAF clock + real `<video>` multi-track decoding synced to playhead, speed & `trimIn`, with live caption/PiP overlays) · 5-tab inspector |
| **Multi-track timeline** | ✅ Full interaction | T1 captions / V2 picture-in-picture / V1 main video / A1 music; pointer drag, edge trimming, magnetic snapping, playhead click/drag, auto-compacting delete |
| **Home / Drafts & AI creation brief** | ✅ Full loop | Draft search & filters; creation page 4-act outline calls real `POST /api/ai/outline` (LLM when key configured, clearly labeled heuristic fallback otherwise); `/generate` passes ratio/duration/auto-caption/auto-music and the editor tracks progress and auto-loads the result |
| **Brand Kit** | ✅ Usable | Custom brand color written live into the Tailwind v4 CSS token `--color-weave-teal` |
| **Asset insights & auto captions** | ✅ Complete loop | Editor AI panel triggers `/analyze` (scene cuts, local Whisper or Whisper API ASR, Vision highlights) with live progress; insert highlight moments or map transcripts into non-overlapping captions in one click (undoable) |
| **Multi-format export drawer** | ✅ Real FFmpeg output | MP4 / MOV / WebM and high/mid/low quality tiers; saves timeline first, tracks progress over `/ws/render/:id` WebSocket with HTTP polling fallback, and downloads via JWT proxy |
| **Go editing & render backend** | ✅ Full-element compositing | Pure-function DSL → FFmpeg `filter_complex`: main-track speed/color/transform/gaps/transitions, PiP overlays with chroma-key, original + multi-track BGM mixing (speed/pitch/denoise/volume), styled ASS subtitle burn-in, plus Whisper API & Vision analysis |

### 🛠 Frontend Stack

| Area | Choice | Why |
| --- | --- | --- |
| AI chat & primitives | **assistant-ui 0.16** (`@assistant-ui/react`) | `ThreadPrimitive` / `MessagePrimitive` / `ComposerPrimitive` / `ThreadPrimitive.Suggestion` out of the box; custom `ChatModelAdapter` supports streaming and `data` parts — no hand-rolled chat state machine |
| Component base | **Radix UI + shadcn-style primitives** | Unstyled accessible foundations (Slider, Switch, Dialog, Slot) with visuals fully under our control — no admin-dashboard look |
| Styling | **Tailwind CSS v4** (`@tailwindcss/vite`) | `@theme` tokens drive the deep graphite palette and live brand-color switching, without global SCSS injection |
| Editor state | **Zustand 5 + Immer 10** | Fast partial subscriptions + immutable snapshot undo/redo stack; drags and slider scrubbing collapse into a single undo entry via transient transactions |
| Framework & build | **React 18.3 · TypeScript 5.6 · Vite 6** | Matches assistant-ui `peerDependencies` (React 18/19) and keeps upgrade cost low |
| Data & i18n | **TanStack Query 5 · Axios · i18next** | Server-state caching decoupled from requests; `zh.json` / `en.json` strictly validated by the CI `check:i18n` gate |
| Testing | **Vitest 4 · Testing Library · jsdom** | 67 tests covering timeline pure functions, store undo, AI intent parsing, a real assistant-ui streaming apply-proposal flow and multi-page interactions |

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
- **Sign in / Register**: `/login` offers password sign-in and account creation tabs; signing in calls `POST /api/auth/login` for a real JWT, while registering calls `POST /api/auth/register` then automatically signs in to obtain the JWT (backend errors are surfaced, never a fake token).
- **Create & import**: `/create` calls `POST /api/projects`, uploads chosen media via presigned URLs + `confirm` (and triggers `/generate` when assets exist). Imports inside the editor's left library upload straight to the current project.
- **Edit & save**: `/editor/:projectId` loads the project's metadata and latest timeline from the backend (or an empty skeleton for new projects — never demo clips). Local edits and applied proposals auto-save with a 1.5s debounce as new timeline versions, or save immediately via the top-bar status / `Ctrl/⌘+S`.
- **Confirm-first AI proposals (true token streaming)**: real-mode chat sends `dryRun: true` over SSE. The backend opens a native streaming request to OpenAI `/chat/completions` (`stream: true`) or Anthropic `/v1/messages` (`stream: true`), incrementally extracts just the natural-language `message` string from the model's JSON stream and emits `delta` events as tokens arrive (no fake post-inference slicing, no raw JSON ops leaked into chat). Once complete, it validates `operations` with dry-run and emits `result`; client disconnects cancel the upstream model request.
- **Real home drafts**: in real mode the home page calls `GET /api/projects` and renders real projects (duration, aspect ratio, updated time), opening `/editor/:id` on click. The “continue” banner opens the most recently updated project, with empty-state CTA and retry on error.
- **Real export & multi-container download**: export saves the latest timeline snapshot first, converts the resolution tier and canvas aspect ratio into exact even pixel dimensions, and submits the chosen container (`mp4` / `mov` / `webm`) plus quality (`high` / `mid` / `low`) to `POST /render`. Finished files download via the JWT-authenticated `GET /api/renders/:id/download` proxy with matching file extensions (e.g. `WeaveClip-12-9.webm`).
- **Real 4-act outline**: clicking Generate Outline on `/create` calls authenticated `POST /api/ai/outline`. With an LLM key it returns 4 LLM-authored acts (title, summary, visual notes, duration allocation); without a key it returns prompt-derived heuristic acts explicitly tagged `source: "heuristic"`. Failures show an inline error instead of faking success.
- **`/generate` options, progress & auto captions/music**: `/generate` accepts `aspectRatio`, `durationSec`, `autoCaption` and `autoMusic`. Before planning, the server transcribes video/audio assets missing transcripts (saving `Analysis.transcript` and feeding transcripts into asset summaries for the LLM), then maps transcript segments onto placed clips by `trimIn` and `speed` into a non-overlapping caption track, applies the chosen canvas ratio, and adds a low-volume BGM track when an audio asset is available. The editor shows a generation status banner and auto-loads the new timeline on completion (or offers a one-click Load button if the user edited meanwhile).
- **Asset analysis & real `<video>` preview**: the editor AI panel runs `POST /analyze` and polls `GET /analysis`, showing scene/segment counts and Vision highlight timestamps with one-click highlight insert and transcript-to-captions. The preview stage pulls media through authenticated `GET /api/assets/:id/stream` and plays real `<video>` streams synchronized to the playhead, playback state and rate, alongside PiP overlays and audio tracks.
- **Lossless parameter persistence**: inspector scale, position, rotation, opacity, in/out animations, voice denoise, optical-flow interpolation, keep-pitch, chroma-key (including key color) and caption styles (size/color/position/font) are persisted in DSL `params` / `style` and fully restored on reload.

#### Elements actually composited by the render compiler

| Element | FFmpeg implementation |
| --- | --- |
| Containers & codecs | `mp4` (libx264 + aac), `mov` (libx264 + aac 256k), `webm` (libvpx-vp9 + libopus); `high`/`mid`/`low` map to CRF |
| Main video track | Looped image clips, `trim` + speed `setpts`, allow-listed `xfade` transitions, hard-cut concat, auto black-slate gap filling |
| Visual params | Percentage brightness/contrast mapped to `eq`; scale/position/rotation composited on a black canvas; `params.interp` enables motion-compensated `minterpolate` |
| PiP & cutout | Overlays all non-main video tracks (not just the first clip): `scale`/`posX`/`posY`/`rotate`/`opacity`, plus `chromakey` cutout with configurable key color |
| Audio mixing | Original audio from main + PiP clips mixed with all audio-track clips: `atempo` (keep pitch) or `asetrate`, `afftdn` denoise, `volume`, `adelay` alignment, `amix` + `alimiter` |
| Subtitles | Styled ASS subtitles (size, color, top/center/bottom alignment, font) burned via libass; Docker image ships `font-noto-cjk` and WenQuanYi fonts so Chinese renders cleanly |

#### Model & storage environment variables

Without model keys the backend falls back to a deterministic heuristic `MockLLM`. Setting any key below switches server and worker to real LLMs:

| Env var | Purpose |
| --- | --- |
| `AI_PROVIDER` | `openai` / `anthropic` / `auto` (default `auto`: Anthropic key first, then OpenAI key) |
| `OPENAI_API_KEY` | OpenAI-compatible API key; also enables Whisper API transcription automatically when the local `whisper` CLI is absent |
| `OPENAI_BASE_URL` / `OPENAI_MODEL` | Custom compatible endpoint (default `https://api.openai.com/v1`) and model (default `gpt-4o-mini`) |
| `ANTHROPIC_API_KEY` | Anthropic Messages API key with native SSE streaming |
| `ANTHROPIC_BASE_URL` / `ANTHROPIC_MODEL` | Custom Anthropic base URL and model name |
| `STORAGE_*` (`PROVIDER`/`ENDPOINT`/`ACCESS_KEY`/`SECRET_KEY`/`BUCKET`/`SECURE`) | Object storage settings; `docker-compose.yml` pre-wires `minio:9000` inside containers for both server and worker |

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
├── types/                # VideoDSL, Clip, 13 EditingOperation type contracts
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

Current frontend status: **12 test files, 67 tests passing**; build with strict `tsc -b` type-checking and `check:i18n` pass.

Backend gates and real FFmpeg end-to-end render checks (run under `server/`):

```bash
go vet ./...
go test -race ./...
# With ffmpeg / ffprobe and CJK fonts installed, render real videos to verify PiP, cutout, mixing, ASS subtitles, MOV/WebM:
WEAVECLIP_FFMPEG_E2E=1 go test -v ./internal/render/...
```

### 🗺 Roadmap

- [x] Basic multi-track timeline and the 13 `EditingOperation` contract
- [x] DSL → FFmpeg render compiler (subtitle generation, transition injection allow-list)
- [x] Scene detection, optional Whisper transcription and Vision frame analysis pipeline
- [x] **UI 2.0 redesign**: deep graphite visual system, assistant-ui co-pilot, previewable/undoable proposals, interactive multi-track timeline
- [x] Token-level LLM streaming in `/chat` SSE (native OpenAI/Anthropic streams + incremental `message` extraction + context cancellation)
- [x] PiP overlay compositing, original-audio + multi-track mixing, styled ASS subtitles and `mp4`/`mov`/`webm` exports
- [x] Inspector visual/audio/speed/cutout parameters persisted losslessly and rendered by FFmpeg
- [x] Real `<video>` multi-source synchronized decoding in preview (streamed via `/api/assets/:id/stream`, aligned to playhead and `trimIn`/`speed`; optical-flow interpolation and cross-track transition blending still follow FFmpeg output)
- [x] Real LLM 4-act outline on `/create`, `/generate` parameter passthrough with ASR captions/BGM, and editor generation progress tracking with auto-refresh
- [x] Editor asset insights panel (one-click highlight insert and transcript captions), WebSocket export progress and sign-up tab
- [ ] Automatic loudness normalization (LUFS), multi-cam alignment and beat-synced auto cuts
- [ ] Custom filter/transition plugins and cloud template collaboration

### 🤝 Contributing & License

Issues and pull requests are welcome! Before contributing, please read [AGENTS.md](./AGENTS.md) (frontend stack and two-accent color conventions) and [CONTRIBUTING.md](./CONTRIBUTING.md). Commit messages should follow Conventional Commits.

- License: [MIT License](./LICENSE)
- Bundled demo thumbnails come from [Unsplash](https://unsplash.com/) (localized under `web/public/samples/`, for demonstration only).
