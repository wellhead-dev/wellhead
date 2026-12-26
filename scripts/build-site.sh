#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
out=site/terminal
rm -rf "$out"
mkdir -p "$out"
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w -X main.version=${WELLHEAD_VERSION:-dev}" -o "$out/wellhead.wasm" ./cmd/wellhead-web
gzip -9n "$out/wellhead.wasm"
mv "$out/wellhead.wasm.gz" "$out/wellhead.wasm.bin"
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/wasm_exec.js"
chmod 644 "$out"/*
