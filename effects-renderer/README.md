# WeaveClip Effects Renderer

特效模式渲染适配层（WO17）。**本目录不包含任何渲染器实现**：渲染本体是
[OpenFilm](https://github.com/openfilm/openfilm)（MIT）的渲染管线，通过 npm 依赖
`openfilm@1.0.0` 引入，`render.mjs` 只做三件事：

1. 把 Go 后端经 OpenFilm Protocol 0.1 导出的工程目录（`film.html` + `assets/` + `subtitles/`）
   标记为 OpenFilm 项目（`.openfilm/id`）；
2. 以 `openfilm film render film.html --out … --no-studio` 无头驱动其
   Playwright Chromium 逐帧渲染 + FFmpeg 编码管线；
3. 把进度/告警/结果翻译成 JSON lines 供 Go 侧消费。

## 安装

```bash
cd effects-renderer
npm ci
npx playwright-core install chromium-headless-shell   # 首次约 100MB
```

国内网络可加镜像：`PLAYWRIGHT_DOWNLOAD_HOST=https://cdn.npmmirror.com/binaries/playwright`。
浏览器安装位置由 `PLAYWRIGHT_BROWSERS_PATH` 决定（默认 `~/.cache/ms-playwright`）。

## 使用

```bash
node render.mjs --check                 # 环境自检（node/openfilm/ffmpeg/浏览器）
node render.mjs --bundle <dir> --out out.mp4 --fps 30 --loudness -14
```

输出 JSON lines：`progress`（0..1）、`note`（OpenFilm 的提示/重试/回退说明）、
`result`（ok/out/seconds/notes）、`error`。

## 与快速模式的关系

同一份时间线 DSL：快速模式走 Go + FFmpeg 编译器；特效模式由后端
`interchange.ExportOpenFilm` 导出为 `film.html` 工程后交给本适配层。
两种模式的不可对应特性都会逐条写入渲染记录的 `warnings`，不静默丢弃。

许可证：MIT。OpenFilm 归属见仓库根 `THIRD_PARTY_NOTICES.md`。
