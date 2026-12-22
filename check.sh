#!/usr/bin/env bash
# Everything that has to pass before a commit: bash check.sh
set -euo pipefail
cd "$(dirname "$0")"
test -z "$(gofmt -l internal cmd test docs)" || { echo "run gofmt -w internal cmd test docs"; exit 1; }
running=()
for system in windows linux darwin; do
  GOOS=$system CGO_ENABLED=0 go vet ./... & running+=($!)
done
for one in "${running[@]}"; do wait "$one"; done # it stops here if any of them failed
go test ./...
