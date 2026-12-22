#!/bin/sh
# Runs inside the container. Packs the programs into a system that lives in memory
# and starts it as a virtual machine with its own memory, processors and disks.
#   start.sh <memory in MB> <processors> <swap in MB> <disk operations per second> <words for init>
set -eu
memory=$1 processors=$2 swap=$3 operations=$4 words=$5
kernel=$(ls /boot/vmlinuz-* | head -n 1)
version=${kernel#/boot/vmlinuz-}

root=/tmp/root
mkdir -p $root/modules $root/dev $root/proc $root/sys $root/tmp
[ ! -d /system ] || cp -a /system/. $root/
cp /in/init /in/lagbox /in/induce /in/raw $root/
for name in virtio_pci virtio_blk ext4; do
  modprobe --show-depends -S "$version" $name
done | awk '$1 == "insmod" && !seen[$2]++ { print $2 }' | {
  n=100
  while read -r path; do
    n=$((n + 1))
    file=$root/modules/$n-$(basename "${path%.xz}")
    case $path in *.xz) xz -dc "$path" > "$file" ;; *) cp "$path" "$file" ;; esac
  done
}
(cd $root && find . | cpio -o -H newc --quiet) > /tmp/system

# Another image may add files to the system and to the disk, see docs/demo.
mkdir -p /disk
truncate -s 768M /tmp/disk && mkfs.ext4 -q -d /disk /tmp/disk
[ "$swap" = 0 ] || { truncate -s "${swap}M" /tmp/swap && chmod 600 /tmp/swap && mkswap /tmp/swap > /dev/null 2>&1; }

drives="-drive file=/tmp/disk,if=virtio,format=raw,cache=writethrough,throttling.iops-total=$operations"
[ "$swap" = 0 ] || drives="$drives -drive file=/tmp/swap,if=virtio,format=raw,cache=writethrough,throttling.iops-total=$operations"
exec qemu-system-x86_64 -enable-kvm -cpu host -smp "$processors" -m "$memory" \
  -nodefaults -nographic -no-reboot -serial stdio -kernel "$kernel" -initrd /tmp/system \
  -append "console=ttyS0 quiet loglevel=3 panic=-1 psi=1 -- $words" $drives
