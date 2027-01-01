# 双渲染模式基准对比（WO17）

> 日期：2027-01-02 · 环境：云端 VM（2 vCPU / 3 GB RAM，Linux）· ffmpeg 4.4.2 · node v22.24.0 · openfilm@1.0.0（chromium-headless-shell 1248）
> 工具：`server/cmd/renderbench`（复用 `jobs` 同一代码路径：快速 = `render.Compile` + ffmpeg；特效 = `interchange.ExportOpenFilm` + `effects.Runner` → OpenFilm CLI）。
> 资源采集：0.25s 间隔采样 `/proc` 进程树（含 ffmpeg / node / chromium 全部子进程），峰值 RSS 为**树内求和**，CPU 时间为树内 utime+stime 累计。每组单独串行运行，无并发争用。

## 测试工程（`server/cmd/renderbench/testdata/`）

| 工程 | 内容 |
|---|---|
| **A** `project-a.json` | 3s · 640×360@30 · 单视频片段（含音轨）+ `animIn: rise`（即 WO17 调研 POC 工程的 DSL 等价形式） |
| **B** `project-b.json` | 12s · 1280×720@30 · 3 段视频（testsrc2 / smptebars / gradients + 正弦音轨）· 转场「叠化」「wipeleft」· `animIn: rise/fade/bounce`、`animOut: fade` · `effectType: vivid` · `denoise: true` · 双字幕（`pop` / `typewriter` 动画） |

素材生成：`testdata/gen-assets.sh`（确定性图案，可复现）；工程 A 素材为 POC 测试片段。

## 结果

| 工程 | 模式 | 墙钟 | 倍率 | CPU 时间 | CPU 占用 | 峰值进程树 RSS | 进程数 | 产物大小 |
|---|---|---|---|---|---|---|---|---|
| A（3s 360p） | 快速 | **0.76 s** | 1× | 0.66 s | 87% | **171 MB** | 2 | 350 KB |
| A（3s 360p） | 特效 | **13.33 s** | **17.5×** | 8.10 s | 61% | **632 MB** | 11 | 482 KB |
| B（12s 720p） | 快速 | **4.54 s** | 1× | 6.59 s | 145% | **717 MB** | 2 | 1.75 MB |
| B（12s 720p） | 特效 | **61.90 s** | **13.6×** | 66.88 s | 108% | **877 MB** | 13 | 3.46 MB |

结论与 UI 成本提示一致：**特效模式墙钟约为快速模式的 14–18 倍，峰值内存约 1.2–3.7 倍**（Chromium 多进程），CPU 总消耗约 10–12 倍。特效模式产物更大（OpenFilm 默认 CRF 16 高质量编码，快速模式 mid 档 CRF 更高）。快速模式默认地位合理；特效模式用于需要网页动效/复杂动画且可接受等待的场景。

注：
- 特效模式墙钟含 Playwright 启动、逐帧截图与编码；`openfilmRenderSeconds`（A 13.4s / B 62.6s）与墙钟基本一致。
- 首次运行需下载 chromium-headless-shell（一次性，不计入上表）。
- 一次特效 B 与 `go test -race` 并行运行测得 183.9s（CPU 争用污染），已单独重跑取 61.9s；两轮独立特效 B（62.8s / 61.9s）相互印证。

## 双向告警实测（不静默丢弃）

**工程 B 快速模式**（1 条）：
- `clip "c3": animIn "bounce" is not a recognized animation in the fast (FFmpeg) pipeline; ignored (use fade/rise/zoom, or switch to effects mode)`

**工程 B 特效模式**（7 条）：
- `caption "cap1": animation "pop" is a fast-mode (ASS) feature; WebVTT ::cue cannot animate, exported as static text`
- `caption "cap2": animation "typewriter" is a fast-mode (ASS) feature; …`
- `clip "c1": audio denoise is a fast-mode (FFmpeg) feature; not carried into the OpenFilm export`
- `transition "叠化" before clip "c2" exported as a cross-fade (OpenFilm expresses transitions as overlapping fades)`
- `transition "wipeleft" before clip "c3" exported as a cross-fade …`
- `quality preset "mid" applies to the fast (FFmpeg) pipeline; effects mode uses OpenFilm's high-quality default encode (CRF 16)`
- `rendering 348 frames with 1 browser…`（OpenFilm note 透传）

## 基准抓出并修复的真实 Bug

特效 B 首跑失败：OpenFilm 严格校验拒收导出的 `<track … id="t1">`（协议只允许 `kind/src/srclang/label`）。已修复 `interchange` 导出器（去掉 `id` 属性）并加回归测试 `TestExportOpenFilm_TrackAttrsStrict`。这正是"两个模式各跑一遍测试工程"的价值。

## 复现

```bash
cd server
bash cmd/renderbench/testdata/gen-assets.sh /tmp/bench-assets   # 工程 B 素材
go build -o /tmp/renderbench ./cmd/renderbench

# 快速
/tmp/renderbench --dsl cmd/renderbench/testdata/project-b.json \
  --asset 1=/tmp/bench-assets/a.mp4 --asset 2=/tmp/bench-assets/b.mp4 --asset 3=/tmp/bench-assets/c.mp4 \
  --mode fast --out /tmp/out-b-fast.mp4 --width 1280 --height 720 --fps 30 --quality mid

# 特效（需先在 effects-renderer/ 执行 npm ci 并安装 chromium-headless-shell）
/tmp/renderbench --dsl cmd/renderbench/testdata/project-b.json \
  --asset 1=/tmp/bench-assets/a.mp4 --asset 2=/tmp/bench-assets/b.mp4 --asset 3=/tmp/bench-assets/c.mp4 \
  --mode effects --out /tmp/out-b-effects.mp4 --width 1280 --height 720 --fps 30 \
  --effects-dir ../effects-renderer
```

资源占用可用任意进程树 RSS 采样器包裹（本次用 0.25s `/proc` 采样，树内求和）。
