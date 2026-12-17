#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"

GO_BIN="${GO:-}"
if [ -z "$GO_BIN" ]; then
  if command -v go >/dev/null 2>&1; then
    GO_BIN=go
  else
    GO_BIN=/Users/stupidbear/go/go1.27.3/bin/go
  fi
fi

if [ "${SKIP_FRONTEND:-0}" != "1" ]; then
  echo "==> 构建前端到 web/dist"
  npm --prefix "$ROOT/frontend" run build
fi

if [ ! -f "$ROOT/web/dist/index.html" ]; then
  echo "错误: web/dist 不存在，请先执行 ./build.sh 构建前端" >&2
  exit 1
fi

echo "==> 构建后端单文件程序（前端已 embed）"
cd "$ROOT"
"$GO_BIN" build -o cicd-server .

echo "==> 完成: $ROOT/cicd-server"
