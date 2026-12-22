#!/usr/bin/env bash
# Cause each slowdown in random order and let lagbox guess. It is not told which one runs.
# "half" keeps half of the cores busy: that is not a problem, so the right answer is none.
#   bash test/induce/run.sh [rounds]
set -euo pipefail
cd "$(dirname "$0")/../.."
half=$(( $(nproc) / 2 ))
right=0; total=0
for _ in $(seq "${1:-1}"); do
  for cause in $(printf 'cpu\nonecore\ndisk\nhang\nhalf\nnone\n' | shuf); do
    before=2; seconds=7; run=$cause
    case "$cause" in hang) before=7; seconds=12;; half) run=cpu;; esac # Windows calls a window hung after 5 seconds
    if [ "$cause" != none ]; then
      GOMAXPROCS=$([ "$cause" = half ] && echo "$half" || nproc) ./dist/induce.exe -cause "$run" -seconds "$seconds" & sleep "$before"
    fi
    answer=$(./dist/lagbox.exe -json -seconds 4 | tr -d '\r')
    wait
    got=$(grep -m1 '"cause"' <<<"$answer" | cut -d'"' -f4); who=$(grep -m1 '"culprit"' <<<"$answer" | cut -d'"' -f4 || true)
    case "$cause" in cpu) want="program induce";; onecore) want="one-core induce";; disk) want="disk induce";; hang) want="frozen induce";; *) want="none ";; esac
    total=$((total + 1)); mark=WRONG; [ "$got $who" = "$want" ] && { right=$((right + 1)); mark=ok; }
    printf '%-6s %-8s -> %-9s %s\n' "$mark" "$cause" "$got" "$who"
    sleep 1
  done
done
echo "$right of $total right"
