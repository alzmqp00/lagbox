# The small computer of test/vm, with Node.js on its disk.
FROM node:22-slim AS node
FROM lagbox-vm
COPY --from=node /usr/local/bin/node /disk/node
COPY --from=node /lib/x86_64-linux-gnu/libdl.so.2 /lib/x86_64-linux-gnu/libm.so.6 /lib/x86_64-linux-gnu/libgcc_s.so.1 \
     /lib/x86_64-linux-gnu/libpthread.so.0 /lib/x86_64-linux-gnu/libc.so.6 /usr/lib/x86_64-linux-gnu/libstdc++.so.6 /system/lib/x86_64-linux-gnu/
COPY --from=node /lib64/ld-linux-x86-64.so.2 /system/lib64/
COPY build.js /disk/build.js
