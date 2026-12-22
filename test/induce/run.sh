#!/usr/bin/env bash
# Cause each slowdown in random order and let lagbox guess. It is not told which one runs.
#   half    half of the cores are at work: that is not a problem, so the right answer is none
#   misled  while one program keeps the disk busy, another moves far more data that never
#           touches the disk: through a pipe, or from the cache in memory
# Two causes at once are tested in test/vm, where the disk has a fixed speed.
#
#   brief   programs that work for a moment only, one after the other on every core
#   files   only by name, and only with an antivirus: many small new files
#   traffic half of the threads move data in memory: the processor is half idle, and
#           everything that needs the memory waits. No task manager shows this
#   ports   Windows: 14,000 of the 16,384 network ports are in use
#   promise only by name, Windows: all virtual memory is promised, and none of it used
#   memory  only by name, and only on a computer that nobody needs: it fills all of it
#
#   bash test/induce/run.sh [rounds [causes]]
set -euo pipefail
cd "$(dirname "$0")/../.."
rounds=${1:-1}; shift || true
end=""; [ "$(go env GOOS)" = windows ] && end=.exe
[ $# -gt 0 ] || set -- cpu brief onecore disk hang half misled none traffic ${end:+ports}
CGO_ENABLED=0 go build -trimpath -o "dist/lagbox$end" ./cmd/lagbox
go build -o "dist/induce$end" ./test/induce
go build -o "dist/raw$end" ./cmd/raw
cp "dist/induce$end" "dist/noise$end" # the same program under another name
processors=$(nproc 2> /dev/null || sysctl -n hw.logicalcpu)
half=$((processors / 2))
right=0; total=0
for _ in $(seq "$rounds"); do
  # These two come last. After them the system has a lot to tidy up, and that is a slowdown of its own.
  for cause in $(printf '%s\n' "$@" | sort -R | awk '$1 == "promise" || $1 == "memory" { late[$1] = $1; next } { print } END { print late["promise"], late["memory"] }'); do
    before=2 seconds=9
    noise=() load=(-cause "$cause")
    case $cause in
      hang) before=7 seconds=12;; # Windows calls a window hung after 5 seconds
      half) load=(-cause cpu -threads "$half");;
      promise) before=12 seconds=24;;
      traffic) load=(-cause traffic -threads "$half");;
      memory) before=25 seconds=50; load=(-cause memory -megabytes $(($(sysctl -n hw.memsize 2> /dev/null || awk '/MemTotal/ { print $2 * 1024 }' /proc/meminfo) / 1048576 * 13 / 10)));;
      misled) load=(-cause disk) noise=(-cause "$( ((RANDOM % 2)) && echo pipe || echo cache)");;
    esac
    recorder=""
    if [ "$cause" = memory ] && [ -n "$end" ]; then
      # A Windows computer without memory can need half a minute to start a program, and
      # then the lag is over. So lagbox records before it begins, and is asked afterwards.
      rm -rf dist/box && mkdir -p dist/box
      export LOCALAPPDATA; LOCALAPPDATA=$(cygpath -w "$PWD/dist/box")
      "./dist/lagbox$end" record > /dev/null & recorder=$!
      "./dist/raw$end" -parts -seconds 60 > dist/parts.txt & # what is slow while nothing moves
      sleep 12
      before=46 seconds=45
    fi
    [ ${#noise[@]} = 0 ] || "./dist/noise$end" "${noise[@]}" -seconds "$seconds" &
    [ "$cause" = none ] || "./dist/induce$end" "${load[@]}" -seconds "$seconds" &
    [ "$cause" = none ] || sleep "$before"
    "./dist/raw$end" -seconds 4 > dist/raw.txt & # what the system says in the same seconds
    if [ -n "$recorder" ]; then
      kill "$recorder"
      answer=$("./dist/lagbox$end" -json back 2m | tr -d '\r')
      # what was recorded, and whether there is a hole in it
      echo "       slow: $(paste -sd'|' dist/parts.txt)"
      echo "       recorded: $(cat dist/box/lagbox/box-*.jsonl | sed -E 's/.*T[0-9]+:([0-9:]+)\.[^"]*".*"memFree":([0-9]+)[0-9]{6},.*"pageIns":([0-9]+),"pageOuts":([0-9]+).*/\1 \2MB \3\/\4/' | paste -sd'|' -)"
    else
      answer=$("./dist/lagbox$end" -json -seconds 4 | tr -d '\r')
    fi
    if [ "$cause" = memory ] && [ "$(uname)" = Darwin ]; then
      { sysctl kern.memorystatus_level kern.memorystatus_vm_pressure_level vm.swapusage vm.page_free_count vm.page_pageable_internal_count; vm_stat 1 2> /dev/null & sleep 4; kill $!; } > dist/system.txt 2>&1 || true
    fi
    wait
    # every verdict as "cause culprit", the first one first
    got=$(awk -F'"' '/"cause"/ { if (c) print c " " w; c = $4; w = "" } /"culprit"/ { w = $4 } END { print c " " w }' <<<"$answer")
    case $cause in
      cpu | brief) want="program induce";; files) want="antivirus Windows antivirus";; onecore) want="one-core induce";; disk | misled) want="disk induce";;
      hang) want="frozen induce";; traffic) want="memory-traffic induce";; ports) want="network-ports induce";; promise) want="promised induce";; memory) want="memory induce";; *) want="none ";;
    esac
    [ "$cause$half" != half1 ] || want="one-core induce" # half of two or three processors is one
    mark=WRONG; [ "$(head -n 1 <<<"$got")" = "$want" ] && mark=ok
    total=$((total + 1)); [ $mark = ok ] && right=$((right + 1))
    printf '%-6s %-8s %-6s -> %s\n' "$mark" "$cause" "${noise[1]:-}" "$(paste -sd, - <<<"$got")"
    if [ $mark = WRONG ] || [ "$cause" = memory ] || [ "$cause" = promise ]; then echo "$answer"; cat dist/raw.txt dist/system.txt 2> /dev/null || true; fi
    sleep 1
  done
done
echo "$right of $total right"
[ "$right" = "$total" ]
