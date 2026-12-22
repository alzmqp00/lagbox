# lagbox

lagbox explains why a computer is slow, in one sentence, even after the slowdown is over.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/window-dark.png">
  <img src="docs/window.png" width="847" alt="The window of lagbox. At the top: Your computer was out of memory. Node.js needed 14 GB of the 16 GB in this computer. Below it an hour of processor, memory and disk use with the slow moments marked, and a list of them.">
</picture>

<sub>Windows. The day in this picture is an example; the numbers of each event come from the tests.</sub>

- It is a single file for Windows, Linux and macOS. There is nothing to install, and it
  needs no administrator rights.
- It uses no network and changes nothing on the computer.
- It speaks nine languages. [中文說明](README.zh-TW.md)

[Download](https://github.com/alzmqp00/lagbox/releases) ·
[What it recognises](docs/causes.md) ·
[What it does to a computer](SECURITY.md)

## What it says

A task manager shows numbers. lagbox says what they mean, which program is behind it and
what to do. These answers are real; each slowdown was caused on purpose.

Copying a folder with thousands of small files, with half of the processor idle:

> **Windows antivirus is checking the files that cp uses.** The checks keep 7 of 16 cores
> busy, and a program that opens a file has to wait until its check is complete.

Eight threads that move data around in memory. A task manager shows a processor at 62% and
nothing else:

> **Memory access is congested.** Fetching data from memory takes about 4 times as long as
> usual. Programs that move large amounts of data compete for access to memory and for the
> processor cache.

A big compile. Each compiler lives for less than a second, so a task manager hardly sees
them. lagbox works out what they have used:

> **Go is using your whole processor.** It keeps 10 of 16 cores busy, and other programs
> wait only briefly, so you may hardly notice it.

And when the computer is not to blame:

> **Nothing on this computer is overloaded.** If it still feels slow, the cause may be the
> network or the program itself. These cannot be checked here.

If the numbers do not point anywhere, it says so. A wrong culprit is worse than none.

## After the slowdown

By the time a task manager is open, a slowdown is usually over and every number looks
normal. So lagbox can record. On Windows, start `lagbox.exe` with a double click: it checks
the computer and records from then on, also while it is minimised next to the clock. The
slow moments are marked in the graph, and a click on one shows its cause. After a severe
slowdown it shows one message, which can be turned off. "Start at login" in the File menu
explains how to keep it running every day.

Recording takes about 0.6% of one core and 34 MB of memory, or 45 MB with the window. It
keeps the last 24 hours, in at most 20 MB.

## In a terminal

The same is available on every system. `lagbox live` is the window for a terminal:

<img src="docs/live.svg" width="859" alt="lagbox live in a terminal: the answer at the top, three graphs with the slow moments marked, and the list of events below.">

    lagbox               check the computer now
    lagbox live          watch it, with graphs and events
    lagbox record        record, and keep the last 24 hours
    lagbox back 10m      what happened in the last ten minutes
    lagbox at 14:32      what happened around that time
    lagbox events        overheating, blue screens and disk errors recorded by Windows
    lagbox startup       how to start recording at login

A small server with 1 GB of memory, on which a Node.js build ran out of it:

<img src="docs/demo/lagbox.svg" width="800" alt="Somebody types lagbox. After three seconds it answers: Your computer is out of memory. Node.js holds most of it. Later, when everything is fine again, lagbox back 10m says what had happened.">

## Other tools

Task Manager, Process Explorer, htop and btop show what a computer is doing at this moment,
in far more detail than lagbox. atop and sysstat keep a record as well. With all of them you
need to know what to look for. lagbox is for everybody who does not, or who was not looking
when it happened.

## Busy is not the same as slow

A computer that compiles something is busy, and you may not notice it at all. So lagbox
measures the lag itself. While the processor is full, it does a tiny piece of work twice a
second and looks at how long that takes compared with an idle computer:

| busy threads              | the same work takes |
|---------------------------|--------------------:|
| Windows, 14 on 16 threads |           1.1 times |
| Windows, 16 on 16         |           2.1 times |
| Windows, 20 on 16         |           6.3 times |
| Linux, 4 on 4 threads     |           1.5 times |
| Linux, 8 on 4             |           2.1 times |

Below 1.8 it says that the difference is hardly noticeable.

Memory works the same way. Nearly full is a warning. It is called the reason only when
programs stand still because something has to come back from the disk first. And free is not
the same as fine: on a rented computer with 8 GB, a program that wanted 10 brought everything
to a halt while Windows still called 13% of the memory free. lagbox missed that at first, too.

## How well it works

A computer is made slow on purpose, in random order, and lagbox has to name the cause and
the program without being told. Some of the tests are traps: half of the cores at work,
which is not a problem; a program that moves gigabytes through memory while another one
fills the disk; two things going wrong at once.

| | |
|---|---|
| Windows, a desktop computer in daily use | 9 of 9 |
| Windows, a rented computer with 2 processors and 8 GB, with full memory | 6 of 6 |
| Linux, 2 processors and a disk as slow as an old hard drive | 10 of 10 |
| Linux, 4 processors and a cheap SSD | 10 of 10 |
| Linux, no swap space | 10 of 10 |
| macOS, a rented Mac with 14 GB, with full memory | 7 of 7 |

The Linux ones are small virtual machines (`test/vm`), so that the memory can be filled until
it really spills onto the disk. On Windows and macOS that happens on rented machines that are
thrown away afterwards.

All other tests, also those of the window, have passed on Windows 11, on Windows 11 for ARM,
on Windows Server 2022 and 2025, on Ubuntu and on macOS 26.

The first versions got 4 of 8 and 3 of 6, and every wrong answer became a test. These are
clear cases, though, made on purpose. Heat, weak batteries and real games are still to come.
[docs/causes.md](docs/causes.md) says for each cause how lagbox recognises it and whether it
has been tested.

## What it will not do

- **Use the network.** It imports no networking package, and a test fails if somebody adds
  one.
- **Change anything.** It closes nothing and deletes nothing except its own record. It does
  not add itself to the startup programs either; it prints the commands instead.
- **Ask for administrator rights.**
- **Remember private things.** The record holds program names and numbers. No command lines,
  window titles or file names. It stays on your computer, and `lagbox forget` removes it.

It is written in Go with the standard library only, so there is no other code to trust.
[SECURITY.md](SECURITY.md) names the test or the code behind each of these points, and the
limits.

## What it cannot see

- a slow website or a slow line, except when data gets lost
- a program that is slow by itself while the computer is idle
- dropped frames in a game
- on Linux and macOS, a window that does not respond
- on macOS, which program of the system is busy; it only sees that one is
- on macOS, power limits; and heat only as far as the system reports it, which nobody has
  tested on a hot Mac yet

It says so instead of guessing.

## Install

Take the file for your system from the [releases](https://github.com/alzmqp00/lagbox/releases)
and start it. In a terminal on Linux or macOS, for example on a Mac with an Apple processor:

    curl -LO https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-darwin-arm64
    chmod +x lagbox-darwin-arm64
    ./lagbox-darwin-arm64

[docs/verify.md](docs/verify.md) explains how to check a download. The files are not signed,
so Windows may warn you the first time, and so may macOS when a browser downloaded the file.

Or build it, which needs nothing but Go:

    go install github.com/alzmqp00/lagbox/cmd/lagbox@latest

If it blames the wrong program, please
[tell me](https://github.com/alzmqp00/lagbox/issues/new?template=wrong-answer.yml). Those
reports are the most useful thing you can send. [CONTRIBUTING.md](CONTRIBUTING.md) explains
the tests and how to add a cause.
