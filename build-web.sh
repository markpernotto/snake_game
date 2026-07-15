#!/usr/bin/env bash
# Build the WebAssembly game into web/ (ready for Cloudflare Pages).
set -euo pipefail
cd "$(dirname "$0")"

echo "Building WASM..."
GOOS=js GOARCH=wasm go build -o web/snake.wasm .

echo "Copying wasm_exec.js from the Go toolchain..."
GOROOT="$(go env GOROOT)"
if [ -f "$GOROOT/lib/wasm/wasm_exec.js" ]; then
  cp "$GOROOT/lib/wasm/wasm_exec.js" web/wasm_exec.js   # Go 1.24+
else
  cp "$GOROOT/misc/wasm/wasm_exec.js" web/wasm_exec.js   # older Go
fi

echo
echo "Done. Static site is in  web/  :"
echo "  web/index.html            page that loads the game"
echo "  web/wasm_exec.js          Go's WASM support shim"
echo "  web/snake.wasm            the game ($(du -h web/snake.wasm | cut -f1))"
echo "  web/functions/api/scores.js  leaderboard API (Cloudflare Pages Function + D1)"
echo
echo "Preview locally:   (cd web && python3 -m http.server 8080)   ->  http://localhost:8080"
echo "(Note: the leaderboard only works once deployed to Cloudflare with D1 bound.)"
