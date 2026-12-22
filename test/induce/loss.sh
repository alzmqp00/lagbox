#!/usr/bin/env bash
# Lets a rented Linux computer lose one packet in twelve on the way to itself, and asks
# lagbox what is wrong. It changes network settings and needs root for that, so it is
# only for a computer that nobody needs.
set -euo pipefail
cd "$(dirname "$0")/../.."
go build -o dist/lagbox ./cmd/lagbox
go build -o dist/raw ./cmd/raw
folder=$(mktemp -d)
head -c 100M /dev/zero > "$folder/file"
sudo ip link set lo mtu 1500 # like a real network; usually it is 65536
sudo tc qdisc add dev lo root netem loss 8%
python3 -m http.server 8099 --bind 127.0.0.1 --directory "$folder" > /dev/null 2>&1 &
server=$!
trap 'kill $server; sudo tc qdisc del dev lo root; sudo ip link set lo mtu 65536; rm -r "$folder"' EXIT
sleep 1
# At a fixed speed and again and again, so that something is under way when lagbox looks.
for _ in 1 2 3 4; do
  timeout 14 bash -c 'while :; do curl -s --limit-rate 1M http://127.0.0.1:8099/file -o /dev/null || sleep 0.2; done' &
done
sleep 2
dist/raw -seconds 5 > dist/raw.txt &
looking=$!
answer=$(dist/lagbox -json -seconds 5)
wait $looking
echo "$answer"
grep 'fetch' dist/raw.txt
grep -q '"cause": "network"' <<< "$answer"
