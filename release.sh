#!/usr/bin/env bash
# Builds the files of a release: bash release.sh v0.1.0
# The same source and the same Go version give the same bytes on every computer,
# so anybody can check that a download was built from this code.
set -euo pipefail
cd "$(dirname "$0")"
version=${1:?"which version? for example v0.1.0"}
out=${2:-dist/release}
mkdir -p "$out"
for target in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
  system=${target%/*} chip=${target#*/}
  name=lagbox-$system-$chip
  [ "$system" = windows ] && name=$name.exe
  # Settings of the person who builds it, also those that "go env -w" has saved, must not matter.
  GOENV=off GOWORK=off GOFLAGS= GOEXPERIMENT= GOAMD64=v1 GOARM64=v8.0 GOOS=$system GOARCH=$chip CGO_ENABLED=0 go build -trimpath -buildvcs=false \
    -ldflags="-s -w -buildid= -X main.version=$version" -o "$out/$name" ./cmd/lagbox
done
cd "$out"
sha256sum lagbox-* | sed 's/ \*/  /' > SHA256SUMS
cat SHA256SUMS
go version
