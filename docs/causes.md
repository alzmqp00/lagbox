# Why a computer is slow

This is the list that lagbox works through. It is meant to be complete, so it also has
the causes that lagbox cannot see. If you know one that is missing, please open an issue.

**Measured** means that somebody caused it on purpose and lagbox named it without being
told. **From the system** means that the system or the device reports it in so many words,
but nobody has caused it for a test yet: that would take a hot laptop or a dying disk.

## Processor

| What happens | How lagbox knows | |
|---|---|---|
| One program takes all of it | processor time per program, and how much longer other work takes | measured |
| Many programs of the same kind that live for a moment, as in a build or an installation | the time that nobody in the list has used goes to the names that come and go (below) | measured |
| Many programs together do | the same | measured |
| One program is stuck on a single core | time per thread (Windows), per process elsewhere | measured |
| The antivirus checks files, and the programs that open them wait | its processor time, and who asks for the most files (Windows) | measured with Microsoft Defender |
| It is too hot and slows down | throttle time (Linux); thermal zones and the guaranteed speed (Windows); the heat level of macOS | from the system |
| It has reached its power limit | the clock falls while the load and the power stay the same; the limit itself on Linux | from the system |
| The firmware holds it back | "% Performance Limit" of Windows | from the system |
| The charger is too weak | plugged in, and the battery loses more than 5 W | from the system |
| A power-saving setting is on | battery saver, power mode, power plan, platform profile | from the system |
| A device or its driver interrupts all the time | time for interrupts on the worst core | from the system |
| The host of a virtual machine is busy | "steal" time (Linux) | from the system |

### How much longer other work takes

A computer that compiles something is busy, and its owner may not notice that at all. So
while the processor is full, lagbox does a piece of work of 10 ms twice a second and compares
how long it takes with an idle computer:

| Busy threads | The same work takes |
|---|--:|
| Windows, 14 on a processor with 16 threads | 1.1 times as long |
| Windows, 16 on 16 | 2.1 times |
| Windows, 20 on 16 | 6.3 times |
| Linux, 4 on 4 | 1.5 times |
| Linux, 8 on 4 | 2.1 times |

Below 1.8, lagbox says that the difference is hardly noticeable.

### Programs that nobody sees

A compiler, an installer or a script starts programs that live for less than a second. Most
of them begin and end between two looks at the process list. So the processor is full, and
the list explains only half of it. lagbox knows how much time is missing, and each look
finds some programs that have just begun and misses some that were there before. The missing
time goes to those names, in proportion to how hard they worked.

Windows can count the processor time of a group of programs exactly (a job object). That was
used to check the estimate. While
Go's standard library was compiled, about 60 programs per second, the group used 66.9
seconds of processor time, and lagbox had written down 66.9. A first attempt, which looked
only at the programs that had just begun, found 33 of 66.

### The antivirus

Windows checks a file when a program opens it for the first time, and the program waits.
Here, reading a new file of 6 KB took 1.2 to 1.8 ms the first time and 0.04 ms after that.
Copying 14,000 small files kept 7 to 11 of 16 cores busy with checks, while the copying
itself needed less than one. The processor looks half idle, nothing is overloaded, and
copying, installing and compiling are slow all the same.

lagbox says so when the checks take about one core or more. Whose files they are, it
concludes from the number of requests: programs that work with many small files made 9,000
to 67,000 per second. Everything else stayed far below that; a browser reached 4,700 for a
moment. A scan that the antivirus starts by itself could not be tested, because Windows does
not let an ordinary user start one.

## The way to the memory

This one is hard to find by hand. Programs that move a lot of data fill the way between
the processor and its memory, and push each other's data out of the shared cache. The
processor looks half idle, memory is free, and everything is slow anyway.

lagbox times it: it throws a few addresses out of all caches and looks at how long they
take to come back. This is an i5-14400 with ordinary programs next to threads that copy
memory:

| Threads copying | Processor busy | One fetch | Looking up a million-entry table | Counting |
|---:|---:|---:|---:|---:|
| none (8 threads calculate) | 56% |  62 ns | 7 ms | 76 ms |
| 1 | 14% | 107 ns | 10 ms | 66 ms |
| 2 | 18% | 129 ns | 12 ms | 67 ms |
| 4 | 35% | 188 ns | 24 ms | 74 ms |
| 8 | 69% | 232 ns | 45 ms | 81 ms |

Measured on Windows. It works on Intel and AMD processors. On ARM it is there for Linux, but
nobody has tried it on a real computer yet. On an Apple M2 the caches could not be emptied
this way, so on those Macs it is not measured. Which program does it is a guess from who is
busiest, and lagbox says so.

## Memory

| What happens | How lagbox knows | |
|---|---|---|
| It is full, and pages go back and forth (thrashing) | free memory, pages read and written, how long programs wait for them, and pages that were needed again right after they had been thrown out | measured |
| Linux ended a program because no memory was left | the counter of the kernel, also for a container | measured |
| Virtual memory is full while real memory is free | what Windows has promised, compared with what it can promise | measured |
| A driver never gives memory back | memory of the kernel that cannot be moved | from the system |
| Part of the memory is not usable | installed compared with usable (Windows) | from the system |
| Swap space in compressed memory | zram (Linux) | measured |

Two things that a rented Windows computer with 8 GB taught us. When a program wanted 10 GB,
25,000 pages per second went to the disk and as many came back, nothing moved any more, and
13% of the memory still counted as free. And when 99% of the virtual memory was promised
but not used, nothing was slow at all: programs only fail when they ask for more.

## Disk

| What happens | How lagbox knows | |
|---|---|---|
| Requests wait in line | busy time and time per request; on macOS the busy time is an estimate from ten looks per second | measured |
| It is a hard disk with moving parts | the disk says so | from the system |
| It is too hot and slows down | its temperature, its own limit, and its count of slowdowns (NVMe on Windows) | from the system |
| The fast part of an SSD is full | large writes become far slower than minutes before | from the numbers |
| It is failing, worn out or read-only | its own health report (Windows) | from the system |
| It is full | free space on the disk with the system, and on Linux also where `/var`, `/home` and `/tmp` are | from the system |
| A network drive is gone | a program that has not moved at all (Linux) | from the system |

## Containers

Inside a container, Linux still shows the processor and the memory of the whole computer. So
lagbox reads the limits of the container and judges by those: a container that may use two of
64 cores is full when it uses two. This was tested with Docker and cgroup v2. Support for the
older cgroup v1 follows the documentation of the kernel, but nobody has tried it yet.

## Graphics

| What happens | How lagbox knows | |
|---|---|---|
| The card is full | its busiest engine (Windows); AMD cards and the time that programs have used (Linux, not NVIDIA); what the driver reports (macOS) | measured on Windows |
| Its memory is full | what did not fit and went to ordinary memory (Windows); how full it is (Linux, AMD) | from the system |
| It is too hot | its temperature and limit (Windows; Linux with AMD) | from the system |
| A program runs on the weaker of two cards | use per card (Windows) | from the system |

## Everything else

| What happens | How lagbox knows | |
|---|---|---|
| A window does not respond | Windows says so after five seconds | measured |
| The whole computer stands still for a moment | a timer that comes too late | measured |
| The network loses data | packets that had to be sent again | measured on Linux |
| Hardly any network port is free, so that nothing new can connect | how many of the 16,384 ports each program holds (Windows); the event log also tells when it happened earlier | measured |
| Something bad happened earlier: overheating, blue screens, disk errors, a graphics driver that restarted | the event log of Windows, `lagbox events` | from the system |

## What it cannot see

- A slow website, or a slow line without errors. lagbox never uses the network.
- A program that is slow by itself while the computer is idle.
- Dropped frames in a game. Windows no longer updates the numbers that would show them.
- Which of its limits a processor from Intel has hit (PL1, PL2, current, ring). That
  needs a driver with full access to the computer, and lagbox will not install one.
- The temperature on many desktop computers. The mainboard of the one it was written on
  always reports 28 °C, so a low temperature is never used as proof of anything.
- What the programs of macOS itself are doing. The system does not tell others, only how much
  time is missing. lagbox then says "macOS itself", and Activity Monitor shows which one it is.
- Data that gets lost in the network on macOS, and power limits. Heat there is what the system reports; nobody has tested it on a hot
  Mac yet.
- NVIDIA cards on Linux. Their driver tells nobody without its own library.
