#!/usr/bin/env bash
# Makes the picture in the README again. The words and the waiting times are what
# really happened: a Node.js build on a virtual server with 1 GB of memory.
set -euo pipefail
cd "$(dirname "$0")/../.."
bash test/vm/run.sh -m 1024 -c 2 -s 1024 -o 2000 demo > docs/demo/transcript.txt
go run ./docs/demo/draw < docs/demo/transcript.txt > docs/demo/lagbox.svg
