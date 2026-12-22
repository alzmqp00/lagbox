#!/usr/bin/env bash
# Lets a rented Linux computer lose one packet in twelve on the way to itself, and asks
# lagbox what is wrong. It changes network settings and needs root for that, so it is
# only for a computer that nobody needs.
set -euo pipefail
cd "$(dirname "$0")/../.."
go build -o dist/lagbox ./cmd/lagbox
folder=$(mktemp -d)
head -c 100M /dev/zero > "$folder/file"
sudo tc qdisc add dev lo root netem loss 8%
python3 -m http.server 8099 --bind 127.0.0.1 --directory "$folder" > /dev/null 2>&1 &
server=$!
trap 'kill $server; sudo tc qdisc del dev lo root; rm -r "$folder"' EXIT
sleep 1
for _ in 1 2 3 4; do timeout 12 curl -s http://127.0.0.1:8099/file -o /dev/null & done
sleep 2
answer=$(dist/lagbox -json -seconds 5)
echo "$answer"
grep -q '"cause": "network"' <<< "$answer"
