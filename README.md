# lagbox

lagbox tells you in one sentence why your computer is slow. It can also tell you afterwards,
because it keeps a record of the last 24 hours if you let it.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/window-dark.png">
  <img src="docs/window.png" width="847" alt="The window of lagbox. At the top: Your computer was out of memory. Node.js needed 14 GB of the 16 GB in this computer. Below it an hour of processor, memory and disk use with the slow moments marked, and a list of them.">
</picture>

<sub>The Windows version with an invented day. The numbers of its events were measured when the same
things were caused on purpose.</sub>

- One file for Windows, Linux and macOS. It needs no installation and no administrator rights.
- It does not use the network, and it changes nothing on the computer.
- It speaks nine languages. [中文說明](README.zh-TW.md)

[Install](#install) ·
[What it recognises](docs/causes.md) ·
[What it does to a computer](SECURITY.md)

## What it says

A task manager shows numbers. lagbox says what they mean, which program is responsible and
what you can do. The answers below are real. Each slowdown was caused on purpose.

Copying a folder with thousands of small files, while half of the processor was idle:

> **Windows antivirus is checking the files that cp uses.** The checks keep 7 of 16 cores
> busy, and a program that opens a file has to wait until its check is complete.

Eight threads that moved data around in memory. The task manager showed a processor load of
62%, and none of its other numbers looked unusual:

> **Memory access is congested.** Fetching data from memory takes about 4 times as long as
> usual. Programs that move large amounts of data compete for access to memory and for the
> processor cache.

A large build. Each compiler ran for less than a second, so the task manager hardly showed
any of them. lagbox works out how much time they used together:

> **Your processor is fully used, mostly by Go.** It keeps 10 of 16 cores busy, and other
> programs wait only briefly, so you may hardly notice it.

A computer that was not the problem:

> **Nothing on this computer is overloaded.** If it still feels slow, the cause may be the
> network or the program itself. These cannot be checked here.

## Install

Download the file for your system from the
[releases](https://github.com/alzmqp00/lagbox/releases):

| System | File |
|---|---|
| Windows | `lagbox-windows-amd64.exe` |
| Windows on ARM | `lagbox-windows-arm64.exe` |
| Linux | `lagbox-linux-amd64`, `lagbox-linux-arm64` |
| macOS, Apple processor | `lagbox-darwin-arm64` |
| macOS, Intel processor | `lagbox-darwin-amd64` |

**Windows:** double-click the file. The program is not signed, so Windows may warn you the
first time. To use it in a terminal as well, download it under the name `lagbox.exe`:

    curl.exe -L -o lagbox.exe https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-windows-amd64.exe
    .\lagbox

**Linux and macOS**, here for a Mac with an Apple processor:

    curl -L -o lagbox https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-darwin-arm64
    chmod +x lagbox
    ./lagbox

macOS blocks the file when a browser has downloaded it, because it is not signed.
[docs/verify.md](docs/verify.md) says how to open it then.

Move the file to a folder of your `PATH`, such as `/usr/local/bin`, and `lagbox` alone is
enough. With Go 1.27 or later you can also build it yourself:

    go install github.com/alzmqp00/lagbox/cmd/lagbox@latest

[docs/verify.md](docs/verify.md) explains how to check that a download was built from this
source. To remove lagbox, delete the file and the folder that `lagbox help` names in its
last line. If you have set it up to start at login, `lagbox startup` also says how to undo that.

## After the slowdown

When you have opened a task manager, the slowdown is often over and every number looks
normal. That is why lagbox can record.

On Windows, lagbox records while its window is open or minimised next to the clock. The
graph marks the slow moments, and a click on one shows its cause. After a severe slowdown,
lagbox shows one notification, which you can turn off. "Start at login" in the File menu
explains how to run it every day.

Recording takes less than 1% of one processor core and about 20 MB of memory, or 30 MB with
the window. A day of the record takes about 3 MB, and it never grows beyond 20 MB.

## In a terminal

`lagbox live` shows the same as the window, on every system:

<img src="docs/live.svg" width="859" alt="lagbox live in a terminal: the answer at the top, three graphs with the slow moments marked, and the list of events below.">

    lagbox               check the computer now
    lagbox live          watch it, with graphs and events
    lagbox record        record until you press Ctrl+C
    lagbox back 10m      what happened in the last ten minutes
    lagbox at 14:32      what happened around that time
    lagbox forget        delete the record
    lagbox startup       how to start recording at login
    lagbox events        overheating, crashes and disk errors in the event log of Windows
    lagbox help          everything else, such as output in JSON and other languages

Here a Node.js build runs out of memory on a small server with 1 GB:

<img src="docs/demo/lagbox.svg" width="800" alt="Somebody types lagbox. After three seconds it answers: Your computer is out of memory. Node.js needs most of it. Later, when everything is fine again, lagbox back 10m says what had happened.">

## What it cannot see

- a slow website or a slow connection, except when data gets lost on the way or Windows has no
  network port left
- a program that is slow by itself while the computer has nothing to do
- dropped frames in a game
- on Linux and macOS: a window that does not respond
- on macOS: which program of the system is busy, power limits, and data that gets lost in the
  network
- in a container: anything outside of it

## How it decides

A busy computer is not always a slow one. While the processor is full, lagbox does a piece of
work that takes 10 milliseconds, twice a second, and measures how much longer it takes than
usual. During a build with 14 busy threads on a processor with 16, that was 1.1 times as
long, and nobody would have noticed. With 20 threads it was 6 times as long.

For memory, lagbox looks at whether programs have to stand still until something has come
back from the disk. The amount of free memory alone can mislead: on a computer with 8 GB, a
program that needed 10 GB brought everything to a halt while Windows still reported 13% of
the memory as free.

[docs/causes.md](docs/causes.md) lists every cause, how lagbox recognises it, and whether
that has been tested.

## How well it works

For a test, a script slows a computer down in random order, and lagbox has to name the cause
and the program without being told. Some tests are traps. For example, half of the cores are
at work, which is no problem, or one program moves gigabytes through memory while another one
fills the disk.

| Computer | Right answers |
|---|---|
| Windows 11 desktop computer in daily use | 10 of 10 |
| Windows Server, 2 processors, 8 GB, including full memory | 7 of 7 |
| Linux, 2 processors, a disk as slow as an old hard disk | 10 of 10 |
| Linux, 4 processors, a cheap SSD | 10 of 10 |
| Linux without swap space | 10 of 10 |
| macOS, including full memory | 7 of 7 |

These slowdowns were caused on purpose and are clear cases. Real ones can be less clear.
Heat, power limits and weak chargers have only been tested with invented numbers so far,
because that takes a hot laptop. The first versions of lagbox got 4 of 8 and 3 of 6 right,
and every wrong answer has become a test.

[GitHub runs the tests](https://github.com/alzmqp00/lagbox/actions/workflows/test.yml) on
Windows, Ubuntu and macOS after every change, with the full output. The Linux machines come
from `test/vm`, and `bash test/induce/run.sh` runs the tests on your own computer. It leaves
out the one that fills the memory unless you name it.

## What it will not do

- **Use the network.** It imports no networking package, and a test fails if somebody adds
  one.
- **Change anything.** It closes no program and deletes nothing except its own record. It
  does not add itself to the startup programs. It only explains how you can do that.
- **Ask for administrator rights.**
- **Remember private things.** The record holds program names and numbers, but no command
  lines, window titles or file names. It stays on your computer.

lagbox is written in Go and uses only its standard library, so there is no other code that
you would have to trust. [SECURITY.md](SECURITY.md) names the code or the test behind each of
these points.

## Questions

**Does it have to run all the time?** No. `lagbox` checks the computer in four seconds. Only
to look back does it have to have been running at that time.

**What happens when the computer sleeps or restarts?** The record continues in the same
file. When you ask about a time that was not recorded, lagbox says so.

**Which versions does it run on?** Go 1.27 needs
[Windows 10 or later, or macOS 13 or later](https://go.dev/wiki/MinimumRequirements).
lagbox has been tried on Windows 11, also on ARM, on Windows Server 2022 and 2025, on Ubuntu,
Debian 13 and macOS 26. Nobody has tried it on Windows 10 yet.

**How does it differ from other tools?** Task Manager, Resource Monitor, Process Explorer,
htop and btop show what a computer is doing at this moment, in far more detail. atop and
sysstat also keep a record. All of them expect you to know which number matters. lagbox is for
people who do not know that, or who were not looking when it happened.

**It blames the wrong program.** Please
[report it](https://github.com/alzmqp00/lagbox/issues/new?template=wrong-answer.yml). The form
asks for the numbers that are needed to turn it into a test.

[CONTRIBUTING.md](CONTRIBUTING.md) explains the tests and how to add a cause.

## License

[MIT](LICENSE)
