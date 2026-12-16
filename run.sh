#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT"

ADDR="${ADDR:-:18080}"
DATA_DIR="${DATA_DIR:-$ROOT/data}"

exec ./cicd-server -addr "$ADDR" -data "$DATA_DIR" "$@"
