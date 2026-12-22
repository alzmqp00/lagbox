#!/usr/bin/env bash
# Cause each slowdown in random order and let lagbox guess. It is not told which one runs.
#   bash test/induce/run.sh [rounds]
set -euo pipefail
cd "$(dirname "$0")/../.."
right=0; total=0
for _ in $(seq "${1:-1}"); do
  for cause in $(printf 'cpu\nonecore\ndisk\nnone\n' | shuf); do
    if [ "$cause" != none ]; then ./dist/induce.exe -cause "$cause" -seconds 8 & sleep 2; fi
    answer=$(./dist/lagbox.exe -json -seconds 4 | tr -d '\r')
    wait
    got=$(grep -m1 '"cause"' <<<"$answer" | cut -d'"' -f4); who=$(grep -m1 '"culprit"' <<<"$answer" | cut -d'"' -f4 || true)
    case "$cause" in cpu) want="program induce";; onecore) want="one-core induce";; disk) want="disk induce";; none) want="none ";; esac
    total=$((total + 1)); mark=WRONG; [ "$got $who" = "$want" ] && { right=$((right + 1)); mark=ok; }
    printf '%-6s %-8s -> %-9s %s\n' "$mark" "$cause" "$got" "$who"
    sleep 1
  done
done
echo "$right of $total right"
