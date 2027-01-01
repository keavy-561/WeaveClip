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
    <img src="https://img.shields.io/badge/BoardUI-React_Aria-155DFC" alt="BoardUI" />
    <img src="https://img.shields.io/badge/Go-1.23+-00ADD8?logo=go&logoColor=white" alt="Go" />
    <img src="https://img.shields.io/badge/Cloudflare_Workers_+_D1-Auth-F38020?logo=cloudflare&logoColor=white" alt="Cloudflare Workers + D1" />
    <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-green.svg" alt="MIT License" /></a>
  </p>

  <p>
    <a href="./README.md"><strong>简体中文</strong></a> · <strong>English</strong>
  </p>
</div>

---

**WeaveClip** is an **AI-native video editing workspace**: official website + post-login web demo + five-zone pro editor + Go editing/render backend + a Cloudflare unified auth microservice. The editor benchmarks CapCut Pro (Jianying), but the soul is different: **AI is not a black-box auto-editor — it is your editing co-pilot**. Every conversation produces an **Edit Proposal** that you can **preview, apply and undo**; nothing lands on the real timeline until you confirm it.

> **Product form today**: the landing page (`/`) and login page (`/login`) are live; after login the web app is a **demo edition** (`/app`: basic demo features + light WebM export). Full uploads, real LLMs / Whisper and FFmpeg rendering come from the Go backend / self-hosted deployment. **A Tauri 2 desktop shell now lives in `desktop/` (the Go backend ships as a local sidecar); installers must be built on a machine with a Rust toolchain — see [`desktop/README.md`](./desktop/README.md).**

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
| In-app component base | **Radix UI + shadcn-style primitives** | Unstyled accessible foundations (Slider, Switch, Dialog, Slot) with visuals fully under our control — no admin-dashboard look |
| Landing / login components | **BoardUI native free components** (React Aria + Tailwind v4, source copied to `web/src/components/base`) | Button / ButtonLink / SocialButton / Input / Badge copy-paste sources used directly to match the reference site without hand-rolling; paid components covered by the same approach as our lumiDesign re-implementation |
| Styling | **Tailwind CSS v4** (`@tailwindcss/vite`) | `@theme` tokens drive the deep graphite palette and live brand-color switching, without global SCSS injection |
| Editor state | **Zustand 5 + Immer 10** | Fast partial subscriptions + immutable snapshot undo/redo stack; drags and slider scrubbing collapse into a single undo entry via transient transactions |
| Framework & build | **React 18.3 · TypeScript 5.6 · Vite 6** | Matches assistant-ui `peerDependencies` (React 18/19) and keeps upgrade cost low |
| Data & i18n | **TanStack Query 5 · Axios · i18next** | Server-state caching decoupled from requests; `zh.json` / `en.json` strictly validated by the CI `check:i18n` gate |
| Testing | **Vitest 4 · Testing Library · jsdom** | 13 test files / 81 tests covering timeline pure functions, store undo, AI intent parsing, a real assistant-ui streaming apply-proposal flow, landing / login / light-export helpers and multi-page interactions |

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

### 🔁 OpenFilm Protocol Interchange

| Part | Implementation |
| --- | --- |
| **Interchange (OpenFilm Protocol 0.1)** | [OpenFilm](https://github.com/openfilm/openfilm) (MIT, open-source AI video agent) describes a film as `film.html`; WeaveClip uses a timeline DSL. Because the two rendering stacks differ (Chromium frame rendering vs. FFmpeg), WeaveClip implements the protocol independently in Go (`server/internal/interchange`, no OpenFilm source copied — see `THIRD_PARTY_NOTICES.md`). **Import** `POST /api/projects/:id/interchange/openfilm/import`: upload an OpenFilm project zip (or a single `film.html`); media inside the bundle becomes project assets and `<video>/<img>/<audio>` clips, `#t=in,out`, `speed/volume`, stage boxes, `rotate/opacity`, `overrides.fade` and `<track kind="captions">` subtitles are converted into a new timeline version, with every untranslatable feature reported in `warnings`. **Export** `POST /api/projects/:id/interchange/openfilm/export`: the latest timeline becomes a zip with `film.html` + WebVTT subtitles + media that opens directly in OpenFilm. Entry points live in the editor media panel and the export drawer |

### 🎞️ Dual Render Modes (Fast / Effects)

| Part | Implementation |
| --- | --- |
| **Fast mode (default)** | The existing Go + FFmpeg pipeline: DSL → pure-function `filter_complex` compilation. Light on resources and quick. Unrecognized transition/animation/effect names are listed item by item in `warnings` (ignored, but honestly reported — never silently dropped) |
| **Effects mode** | The same timeline DSL is exported via `interchange.ExportOpenFilm` into an OpenFilm Protocol 0.1 project (`film.html` + WebVTT + media), then rendered by [OpenFilm](https://github.com/openfilm/openfilm)'s Playwright Chromium **frame-by-frame** pipeline (MIT, npm runtime dependency `openfilm@1.0.0`, no source copied), supporting web animations and complex motion. Adapter `effects-renderer/render.mjs` + Go `internal/effects.Runner` (JSON-lines progress protocol, `--check` environment self-test); output uses the same storage layout as fast mode. **Noticeably slower and heavier on CPU/RAM than fast mode** (see `doc/render-modes-benchmark.md`); the export drawer shows a cost notice when selected |
| **Selection & memory** | Two mode cards in the export drawer; the last choice is remembered in `localStorage`; `POST /api/projects/:id/render` takes `mode: fast|effects`. If the effects renderer is unavailable (deps/browser not installed) the API fails loudly with 503 `EFFECTS_RENDERER_UNAVAILABLE` — **no silent fallback** to fast mode |
| **Two-way warnings** | Fast-only features (denoise / frame interpolation / pitch preservation, ASS caption animations, quality presets) do not apply in effects mode; web animations unsupported by fast mode are reported in the other direction. Both directions land in `renders.warnings`, delivered via status polling and the WS completed message, and listed in the UI after completion |

### 🌐 Landing Page, Unified Auth & Web Demo

| Part | Implementation |
| --- | --- |
| **Landing `/`** | Dark immersive hero + white content sections inspired by ai4picture.gemmae.dev: floating glass nav, blue `#155dfc` / white pill buttons, three-column intro tags, browser-frame screenshot, six capability cards, three-step workflow screenshot switcher, model / tool / infra pill matrix, dark CTA and four-column footer; bilingual zh/en toggle; built with BoardUI native Button / ButtonLink (React Aria) |
| **Login `/login`** | Light split layout (brand panel + login card). **Only Google sign-up/sign-in and one-click demo login are open**: in remote mode the official Google Identity Services button renders with the Client ID from `GET /v1/auth/config`, and the demo button mints a `role=demo` session. Apple / email code / WeChat entries stay visible but disabled with a “Soon” label; Cloudflare Turnstile is wired with automatic reset after failures |
| **Auth microservice `auth-worker/`** | Cloudflare Worker + D1, zero runtime dependencies (ES256 (recommended) / HS256 dev fallback JWT via Web Crypto). Google ID tokens verified via JWKS RS256 (`aud` / `iss` / `exp` / `nbf` / `email_verified`); access 1h + refresh 30d (stored in D1, rotated on every refresh, reuse of a revoked token nukes all sessions of that user); Turnstile siteverify; Resend 6-digit email OTP (peppered hash, 10 min TTL, lock after 5 failures, 60s cooldown, disabled by default); D1 atomic IP/email rate limiting; CORS allow-list and 16KB body cap. See [`auth-worker/README.md`](./auth-worker/README.md) |
| **Go backend verification bridge** | With `AUTH_MODE=cloudflare`, local email/password endpoints are not registered; `Auth()` / `WSQueryAuth()` verify the microservice JWT (HS256, `iss=weaveclip-auth`, `aud=weaveclip`, `exp` required), look up the local user by `cf_sub`, link by email or create a new one (`role` accepts only `demo` / `user`), then map to the local `user_id`. `APP_ENV=prod` requires `AUTH_MODE=cloudflare`. Local dev keeps `AUTH_MODE=local` for the legacy flow |
| **Web demo `VITE_WEB_DEMO=true`** | After signing in from the landing page, `/app` keeps drafts, timeline editing, preview, AI chat demo and **light export** (`utils/lightExport.ts`: Canvas frame drawing + MediaRecorder WebM, first 12 seconds max, “WeaveClip Web Demo” watermark, no audio track). A demo banner is shown on top. Real uploads, LLM / Whisper and multi-container FFmpeg rendering still require the Go backend / desktop app |
| **Desktop app** | **Tauri 2 shell is in place** (`desktop/`): the window loads `http://127.0.0.1:<port>`; the Go backend runs as a single-machine sidecar (SQLite + local disk + in-process queue) and FFmpeg is bundled. Installers are produced locally with `pnpm tauri build` and uploaded to GitHub Releases |

Deployment secrets and steps live in [`auth-worker/README.md`](./auth-worker/README.md). Required configuration:

| Variable | Where | Notes |
| --- | --- | --- |
| `VITE_API_MODE` / `VITE_API_BASE_URL` | `web/.env.local` | `mock` local demo / `real` talks to the Go backend |
| `VITE_AUTH_API_BASE` | `web/.env.local` | Auth microservice URL (`http://localhost:8787` locally, the Worker domain in production) |
| `VITE_WEB_DEMO` | `web/.env.local` | `true` enables the web demo (forced demo data + light WebM export) |
| `JWT_SECRET` | Worker secret + Go env | **Must match on both sides**, ≥ 32 random characters |
| `GOOGLE_CLIENT_ID` | Worker `[vars]` | Google OAuth Web Client ID (add site domain and `localhost:3000/4173` to Authorized JavaScript origins) |
| `TURNSTILE_SITE_KEY` / `TURNSTILE_SECRET` | Worker `[vars]` / secret | Cloudflare Turnstile human verification |
| `RESEND_API_KEY` / `RESEND_FROM` | Worker secrets | Email OTP (`ENABLE_EMAIL_OTP=true` to open) |
| `ALLOWED_ORIGINS` / `APP_URL` | Worker `[vars]` | CORS allow-list and site URL |

```bash
# Run the auth microservice locally (details in auth-worker/README.md)
cd auth-worker
npx wrangler d1 migrations apply weaveclip-auth --local
cp .dev.vars.example .dev.vars   # fill JWT_SECRET / GOOGLE_CLIENT_ID / TURNSTILE_* / RESEND_*
npx wrangler dev                 # http://localhost:8787

# Frontend with unified auth + web demo
cd web && echo "VITE_API_MODE=real
VITE_AUTH_API_BASE=http://localhost:8787
VITE_WEB_DEMO=true" > .env.local && pnpm dev
```

### 🧩 AI Agent Harness (tool calling & context engineering for chat editing)

`server/internal/harness/` is a Go implementation modelled on modern coding-agent harnesses (Codex / Claude Code / pi / grok-build). Once a model key is configured, `/api/projects/:id/chat` switches to this path automatically:

| Module | File | What it does |
| --- | --- | --- |
| Tool registry | `tool.go` | `Tool` interface (name / description / JSON Schema / `Execute`), `Registry`, `ToolFunc`; tool panics are recovered into error results |
| Agent loop | `agent.go` | Stream model output → parse tool_calls → run tools in order and append results → loop until no tool calls or `MaxTurns`; events `agent_start / turn_start / text_delta / tool_execution_start|end / turn_end / agent_end / compaction / error` |
| Context engineering | `context.go` | Normalises tool-call/result pairs, truncates oversized tool outputs (keep head & tail), and compacts history into a handoff summary when the estimated token count exceeds the budget |
| Providers | `openai.go` / `anthropic.go` | Streaming tool calling (OpenAI `delta.tool_calls` aggregated by index; Anthropic `tool_use` + `input_json_delta`, `tool_result` merged into user messages) |
| BYOK | `byok.go` | User-supplied model providers (`AI_PROVIDER` + `OPENAI_*` / `ANTHROPIC_*`, any OpenAI-compatible `base_url`); keys never leave the machine |
| BYOK UI | `web/src/components/AISettingsDialog.tsx` | Gear icon in the top nav (real-backend mode only): provider / API key / base URL / model, saved to the local Go service via `PUT /api/settings/ai`; the key never touches browser storage |
| Editing tools | `service/chat_harness.go` | `timeline_get`, `assets_list`, `timeline_apply_operations` (reuses `ai.ApplyOperations` + full validation; invalid operations are rejected with a reason) |

**Where the code comes from**: the agent loop is ported from [earendil-works/pi](https://github.com/earendil-works/pi) (MIT), context normalisation/compaction from [openai/codex](https://github.com/openai/codex) (Apache-2.0), and the tool interface follows [google/adk-go](https://github.com/google/adk-go) (Apache-2.0). Every ported file carries a provenance header; the full list and license texts are in [`THIRD_PARTY_NOTICES.md`](./THIRD_PARTY_NOTICES.md).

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

Open `http://localhost:3000` (official landing page; the Login button goes to `/login`, which supports demo / mock Google one-click sign-in in Mock mode), then `/app` (workspace drafts) after sign-in — or go straight to `/create` (creation brief) / `/editor/demo-tokyo` (pro editor).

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
- **Unified identity**: the landing page and the app share `/login` (Google sign-in + one-click demo account; other methods kept but disabled). The default remote mode uses the Cloudflare Worker `auth-worker/` to issue JWTs (`VITE_AUTH_API_BASE`), and the Go backend in `AUTH_MODE=cloudflare` only verifies them and provisions/links local users; local dev may keep `AUTH_MODE=local` to retain the legacy email/password endpoints.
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
│   ├── base/             # BoardUI native components (Button / ButtonLink / SocialButton / Input / Badge ...)
│   ├── auth/             # TurnstileWidget
│   ├── ui/               # shadcn-style primitives (Button / Slider / Switch / Dialog ...)
│   ├── assistant/        # assistant-ui Weave chat + proposal card (data part renderer)
│   ├── editor/           # Left library, preview stage, inspector, export drawer (with light WebM export), Brand Kit
│   └── timeline/         # Multi-track timeline (drag / trim / snap / playhead)
├── data/mockProject.ts   # Default VideoDSL, local samples and demo drafts
├── hooks/useLightPageTheme.ts  # light theme + 16px base font for landing / login
├── pages/                # Landing / Login (unified auth) / Home (/app workspace) / Create / Editor
├── services/             # Axios service layer (api / asset / timeline / generate / auth / authWorker)
├── stores/editorStore.ts # Zustand + Immer timeline state, undo stack, proposal lifecycle
├── styles/boardui/       # BoardUI theme / typography (Tailwind v4 tokens)
├── types/                # VideoDSL, Clip, 13 EditingOperation type contracts
├── utils/
│   ├── chatAdapter.ts    # assistant-ui ChatModelAdapter (Mock streaming + Real API)
│   ├── aiMockPlan.ts     # zh/en intent parsing → native EditingOperation[]
│   ├── timelineOps.ts    # Editing pure functions (trim/split/delete/compact/snap)
│   ├── lightExport.ts    # Web demo Canvas + MediaRecorder light WebM export
│   └── dslAdapter.ts     # Frontend ↔ backend DSL conversion
└── locales/              # zh.json / en.json bilingual resources

auth-worker/              # Cloudflare Worker + D1 unified auth microservice (see its README)
server/                   # Go Gin API + FFmpeg render backend (AUTH_MODE=local|cloudflare)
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

Current frontend status: **13 test files, 81 tests passing**; build with strict `tsc -b` type-checking and `check:i18n` pass.

The auth microservice (`auth-worker/`) uses Node native strip-types tests (15 cases):

```bash
cd auth-worker
node --experimental-strip-types --test src/*.test.ts
```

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
- [x] **Landing page** (ai4picture-inspired visuals, BoardUI free components, bilingual) and light unified login page (Google-only open + one-click demo login + other entries kept disabled)
- [x] **Cloudflare Worker + D1 unified auth microservice** (Google JWKS verification, Turnstile, Resend email OTP, D1 rate limiting, refresh rotation) and Go `AUTH_MODE=cloudflare` verification bridge
- [x] **Web demo edition** (`VITE_WEB_DEMO`: basic demo features + Canvas light WebM export, ≤12s with watermark)
- [x] Desktop app: Tauri 2 shell + Go sidecar + bundled FFmpeg (`desktop/`)
- [ ] Automated desktop builds in CI and code signing (the current GitHub App token lacks the `workflow` scope; build locally or on a self-hosted runner)
- [ ] Enable email OTP / Apple / WeChat sign-in (APIs ready; awaiting keys and frontend enablement)
- [x] Automatic loudness normalization (LUFS), multi-cam alignment and beat-synced auto cuts (render defaults to -14 LUFS `loudnorm`; analysis stores beats / multicam offsets; generate snaps cuts to beats)
- [ ] Custom filter/transition plugins and cloud template collaboration

### 🤝 Contributing & License

Issues and pull requests are welcome! Before contributing, please read [AGENTS.md](./AGENTS.md) (frontend stack and two-accent color conventions) and [CONTRIBUTING.md](./CONTRIBUTING.md). Commit messages should follow Conventional Commits.

- License: [MIT License](./LICENSE)
- Bundled demo thumbnails come from [Unsplash](https://unsplash.com/) (localized under `web/public/samples/`, for demonstration only).
