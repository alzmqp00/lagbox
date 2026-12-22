#!/usr/bin/env bash
# Cause each slowdown in random order and let lagbox guess. It is not told which one runs.
#   half    half of the cores are at work: that is not a problem, so the right answer is none
#   misled  while one program keeps the disk busy, another moves far more data that never
#           touches the disk: through a pipe, or from the cache in memory
# Two causes at once are tested in test/vm, where the disk has a fixed speed.
#
#   bash test/induce/run.sh [rounds [causes]]
set -euo pipefail
cd "$(dirname "$0")/../.."
rounds=${1:-1}; shift || true
[ $# -gt 0 ] || set -- cpu onecore disk hang half misled none
cp dist/induce.exe dist/noise.exe # the same program under another name
half=$(( $(nproc) / 2 ))
right=0; total=0
for _ in $(seq "$rounds"); do
  for cause in $(printf '%s\n' "$@" | shuf); do
    before=2 seconds=9
    noise=() load=(-cause "$cause")
    case $cause in
      hang) before=7 seconds=12;; # Windows calls a window hung after 5 seconds
      half) load=(-cause cpu -threads "$half");;
      misled) load=(-cause disk) noise=(-cause "$( ((RANDOM % 2)) && echo pipe || echo cache)");;
    esac
    [ ${#noise[@]} = 0 ] || ./dist/noise.exe "${noise[@]}" -seconds "$seconds" &
    [ "$cause" = none ] || ./dist/induce.exe "${load[@]}" -seconds "$seconds" &
    [ "$cause" = none ] || sleep "$before"
    answer=$(./dist/lagbox.exe -json -seconds 4 | tr -d '\r')
    wait
    # every verdict as "cause culprit", the first one first
    got=$(awk -F'"' '/"cause"/ { if (c) print c " " w; c = $4; w = "" } /"culprit"/ { w = $4 } END { print c " " w }' <<<"$answer")
    case $cause in
      cpu) want="program induce";; onecore) want="one-core induce";; disk | misled) want="disk induce";;
      hang) want="frozen induce";; *) want="none ";;
    esac
    mark=WRONG; [ "$(head -n 1 <<<"$got")" = "$want" ] && mark=ok
    total=$((total + 1)); [ $mark = ok ] && right=$((right + 1))
    printf '%-6s %-8s %-6s -> %s\n' "$mark" "$cause" "${noise[1]:-}" "$(paste -sd, <<<"$got")"
    sleep 1
  done
done
echo "$right of $total right"
