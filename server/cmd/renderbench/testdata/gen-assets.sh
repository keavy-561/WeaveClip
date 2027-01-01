#!/usr/bin/env bash
# 生成 project-b 的三段 4s 720p 测试素材（确定性图案 + 正弦音轨）。
set -euo pipefail
dir="${1:-.}"
mkdir -p "$dir"
ffmpeg -v error -y -f lavfi -i "testsrc2=size=1280x720:rate=30:duration=4" -f lavfi -i "sine=frequency=440:duration=4" -c:v libx264 -preset veryfast -crf 20 -c:a aac -shortest "$dir/a.mp4"
ffmpeg -v error -y -f lavfi -i "smptebars=size=1280x720:rate=30:duration=4" -f lavfi -i "sine=frequency=660:duration=4" -c:v libx264 -preset veryfast -crf 20 -c:a aac -shortest "$dir/b.mp4"
ffmpeg -v error -y -f lavfi -i "gradients=size=1280x720:rate=30:duration=4" -f lavfi -i "sine=frequency=880:duration=4" -c:v libx264 -preset veryfast -crf 20 -c:a aac -shortest "$dir/c.mp4"
