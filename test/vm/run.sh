#!/usr/bin/env bash
# The blind test on a computer that may break: a virtual machine inside a container.
# It has its own small memory, so filling it up cannot hurt anybody. Needs Docker and KVM.
#   bash test/vm/run.sh [options for one machine]
#     -m 512      memory in MB         -c 4      processors
#     -s 1024     swap in MB, or 0     -o 2000   disk operations per second; an old hard disk has about 120
#     -v          show the measurements
#   ... followed by the tests: cpu onecore half disk memory none cpu+disk cpu+memory disk+pipe disk+cache
#   or by loads that are only measured, such as cpu:8 (threads) disk:4 (writers) memory:120 (percent of the memory)
set -euo pipefail
cd "$(dirname "$0")/../.."
memory=512 processors=4 swap=1024 operations=2000 show=
while getopts m:c:s:o:v option; do
  case $option in m) memory=$OPTARG;; c) processors=$OPTARG;; s) swap=$OPTARG;; o) operations=$OPTARG;; v) show=show;; *) exit 2;; esac
done
shift $((OPTIND - 1))
[ $# -gt 0 ] || set -- cpu onecore half disk memory none cpu+disk cpu+memory disk+pipe disk+cache
out=dist/vm; mkdir -p $out
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0
go build -trimpath -o $out/lagbox ./cmd/lagbox
go build -trimpath -o $out/raw ./cmd/raw
go build -trimpath -o $out/induce ./test/induce
go build -trimpath -o $out/init ./test/vm/init
export MSYS_NO_PATHCONV=1 # Git for Windows would change /in and /dev/kvm
here=$PWD; command -v cygpath > /dev/null && here=$(cygpath -m "$PWD")
# The virtual machine cannot hurt this computer, but it needs some of its memory, and
# Docker needs more on top. Once two of them at a time left only 5 % free here.
if command -v powershell > /dev/null; then
  free=$(powershell -NoProfile -Command '[int]((Get-CimInstance Win32_OperatingSystem).FreePhysicalMemory / 1024)' | tr -d '\r')
else
  free=$(awk '/MemAvailable/ { print int($2 / 1024) }' /proc/meminfo)
fi
if [ "$free" -lt $((memory + 2300)) ]; then
  echo "only $free MB of memory are free on this computer, which is too little to start another one"; exit 1
fi
docker build -q -t lagbox-vm "$here/test/vm" > /dev/null
image=lagbox-vm
if [ "$1" = demo ]; then image=lagbox-demo; docker build -q -t $image "$here/docs/demo" > /dev/null; fi
# The first lines come from the machine itself and move the cursor around.
clean() { tr -d '\r' | sed 's/.*Booting from ROM\.\.//; /SeaBIOS/d; /Power down/d; s/\x1b\[[?0-9;]*[a-zA-Z]//g; s/\x1bc//g'; }
if [ "$1" = demo ]; then
  only() { sed -n '/^@ /,$p'; } # nothing but the scene
else
  only() { sed '/^$/d'; }
  echo "$memory MB of memory, $processors processors, $swap MB of swap, $operations disk operations per second"
fi
docker run --rm --name lagbox-vm --network none --device /dev/kvm --cap-drop ALL --security-opt no-new-privileges \
  --memory $((memory + 700))m --memory-swap $((memory + 700))m --cpus "$processors" --pids-limit 200 \
  -v "$here/$out:/in:ro" $image "$memory" "$processors" "$swap" "$operations" "$show $*" | clean | only | tee $out/result.txt
case "$1" in demo | *:*) ;; *) grep -q '^all right$' $out/result.txt ;; esac # a wrong answer is a failure
