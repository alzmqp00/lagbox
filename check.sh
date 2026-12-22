#!/usr/bin/env bash
# Everything that has to pass before a commit: bash check.sh
set -euo pipefail
cd "$(dirname "$0")"
test -z "$(gofmt -l internal cmd test)" || { echo "run gofmt -w internal cmd test"; exit 1; }
for system in windows linux darwin; do GOOS=$system CGO_ENABLED=0 go vet ./...; done
go test ./...
