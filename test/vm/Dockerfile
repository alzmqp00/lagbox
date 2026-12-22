# Everything that is needed to start a very small computer: an emulator and a
# Linux kernel, both from Debian. The programs under test are added when it runs.
FROM debian:trixie-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends qemu-system-x86 linux-image-cloud-amd64 cpio kmod xz-utils e2fsprogs \
 && rm -rf /var/lib/apt/lists/*
COPY start.sh /start.sh
ENTRYPOINT ["sh", "/start.sh"]
