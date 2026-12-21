#!/usr/bin/env bash
set -euo pipefail

DEMO_DIR="/tmp/geppetto-demo"
GEPPETTO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../website/src/writing/geppetto" && pwd)"

setup() {
  local lib="${YZMA_LIB:-$HOME/Library/Caches/seta/llama.cpp/b12359}"
  local model="${GEPPETTO_MODEL:-$HOME/src/.scratch/models/Qwen3-0.6B-Q8_0.gguf}"

  if [[ ! -d "$lib" ]]; then
    echo "error: set YZMA_LIB to the llama.cpp shared libraries (missing: $lib)" >&2
    return 1
  fi
  if [[ ! -f "$model" ]]; then
    echo "error: set GEPPETTO_MODEL to the Qwen3-0.6B Q8_0 GGUF (missing: $model)" >&2
    return 1
  fi

  mkdir -p "$DEMO_DIR/bin"
  (cd "$GEPPETTO_DIR" && go build -o "$DEMO_DIR/bin/loop" ./loop && go build -o "$DEMO_DIR/bin/stream" ./stream)

  python3 - "$DEMO_DIR/config.json" "$lib" "$model" <<'PY'
import json
import sys

json.dump({"lib": sys.argv[2], "model": sys.argv[3]}, open(sys.argv[1], "w"))
PY
}

cleanup() {
  rm -rf "$DEMO_DIR"
}
