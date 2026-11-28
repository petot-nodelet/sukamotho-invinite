#!/usr/bin/env bash
# Build SUKAMOTO binary for STB HG680P (ARM64 + CGO/sqlite).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
OUT="${1:-sukamoto}"
echo "Building $OUT for linux/arm64 (CGO_ENABLED=1)..."
CGO_ENABLED=1 GOOS=linux GOARCH=arm64 go build -o "$OUT" ./cmd/server
echo "OK: $OUT"
file "$OUT" || true
