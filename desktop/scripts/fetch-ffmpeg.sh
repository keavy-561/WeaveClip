#!/usr/bin/env bash
# 准备随包分发的 FFmpeg / ffprobe（Tauri 资源 resources/ffmpeg/ffmpeg, resources/ffprobe/ffprobe）。
# 优先使用环境变量 FFMPEG_BIN / FFPROBE_BIN 指定的本机二进制（需与目标平台一致），否则给出下载指引。
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p src-tauri/resources/ffmpeg src-tauri/resources/ffprobe
if [[ -n "${FFMPEG_BIN:-}" && -x "$FFMPEG_BIN" ]]; then cp "$FFMPEG_BIN" src-tauri/resources/ffmpeg/; else echo "FFMPEG_BIN not set — place a static ffmpeg binary in src-tauri/resources/ffmpeg/ (e.g. from https://github.com/BtbN/FFmpeg-Builds)"; fi
if [[ -n "${FFPROBE_BIN:-}" && -x "$FFPROBE_BIN" ]]; then cp "$FFPROBE_BIN" src-tauri/resources/ffprobe/; else echo "FFPROBE_BIN not set — place ffprobe in src-tauri/resources/ffprobe/"; fi
