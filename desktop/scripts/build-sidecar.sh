#!/usr/bin/env bash
# 编译 Go 后端为 Tauri sidecar：binaries/weaveclip-server-<target-triple>[.exe]
# 用法：scripts/build-sidecar.sh [target-triple]（默认取 `rustc -vV` 的 host）
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$(cd .. && pwd)
TRIPLE="${1:-$(rustc -vV | sed -n 's/^host: //p')}"
EXT=""
case "$TRIPLE" in
  *-windows-*) EXT=".exe"; GOOS=windows ;;
  *-darwin*)  GOOS=darwin ;;
  *)          GOOS=linux ;;
esac
case "$TRIPLE" in
  *x86_64*) GOARCH=amd64 ;;
  *aarch64*|*arm64*) GOARCH=arm64 ;;
esac
mkdir -p src-tauri/binaries
echo "building weaveclip-server for $GOOS/$GOARCH -> binaries/weaveclip-server-$TRIPLE$EXT"
(cd "$ROOT/server" && CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath -ldflags="-s -w" -o "$ROOT/desktop/src-tauri/binaries/weaveclip-server-$TRIPLE$EXT" ./cmd/server)
echo "done."
