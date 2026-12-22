# lagbox

lagbox explains why a computer is slow, in one sentence, even after the slowdown is over.

<img src="docs/window.png" width="847" alt="The window of lagbox. At the top: Your computer was out of memory. Node.js needed 14 GB of the 16 GB in this computer. Below it an hour of processor, memory and disk use with the slow moments marked, and a list of them.">

<sub>Windows. The day in this picture is an example; the numbers of each event come from the tests.</sub>

- It runs on Windows, Linux and macOS as a single file and needs no administrator rights.
- It uses no network and changes nothing on the computer.
- It is available in English and Traditional Chinese ([中文說明](README.zh-TW.md)).

## The window

On Windows, start `lagbox.exe` with a double click. It checks the computer and begins to
record. By the time a task manager is open, a slowdown is usually over and every number
looks normal. lagbox marks the slow moments in the graph; a click on one shows its cause
and the numbers behind it. When minimised, it keeps recording next to the clock.
That matters: a computer without free memory can need half a minute just to start a program.

The window uses only the controls, fonts and icons of Windows. The colours of the graphs
are those of the task manager.

## The terminal

The same answers are available on every system:

<img src="docs/demo/lagbox.svg" width="800" alt="Somebody types lagbox. After three seconds it answers: Your computer is out of memory. Node.js holds most of it. Later, when everything is fine again, lagbox back 10m says what had happened.">

<sub>Real output. A Node.js build filled a small server with 1 GB of memory, a virtual one: [docs/demo](docs/demo).</sub>

    lagbox               check the computer now
    lagbox record        record, and keep the last 24 hours
    lagbox back 10m      what happened in the last ten minutes
    lagbox at 14:32      what happened around that time
    lagbox events        overheating, blue screens and disk errors recorded by Windows
    lagbox startup       how to start recording at login

## Why

It began with a computer on which almost nothing worked any more. A program had filled
the memory. The task manager showed all of the numbers and none of the answer: finding
the program took several commands and knowing what "commit charge" means.

## What it can tell apart

- Memory is full and pages move back and forth to the disk, even while some of it still
  counts as free.
- Memory access is congested: the processor looks half idle, and everything is slow anyway.
- The disk is overloaded, and whether it is too hot, too full or an old hard drive.
- One program takes the whole processor, or many programs share it.
- The processor is busy, but nothing has to wait for it.
- The processor was slowed down: by heat, a power limit, a setting or a weak charger.
- The graphics card is fully used (Windows).
- A program has stopped responding although the computer is working normally (Windows).
- One program is limited by a single core.

[docs/causes.md](docs/causes.md) has the complete list: how lagbox recognises each cause,
which ones were tested on purpose, and which ones it cannot see.

If the numbers do not point anywhere, it says so. A wrong culprit is worse than none.

## Busy is not the same as slow

A computer that compiles something is busy, and you may not notice it at all. So
lagbox also measures the lag itself. When the processor is full, it does a tiny piece
of work twice a second and looks at how long that takes compared with an idle computer:

| busy threads                | the same work takes |
|-----------------------------|--------------------:|
| Windows, 14 on 16 threads   |           1.1 times |
| Windows, 16 on 16           |           2.1 times |
| Windows, 20 on 16           |           6.3 times |
| Linux, 4 on 4 threads       |           1.5 times |
| Linux, 8 on 4               |           2.1 times |

It reports the factor. Below 1.8 it says that the difference is hardly noticeable.

Memory works the same way. Nearly full is a warning. It is called the reason only when
programs stand still because something has to come back from the disk first.

And the other way round: free is not the same as fine. On a rented Windows computer with
8 GB, a program that wanted 10 brought everything to a halt, while Windows still called
13 % of the memory free. lagbox missed that at first, too.

## What it cannot see yet

- the graphics card on Linux and macOS
- a window that does not respond, on Linux and macOS
- a slow network, except when it loses data
- heat and power limits on macOS

It says so instead of guessing.

## What it will not do

- **Use the network.** It imports no networking package, and a test fails if somebody
  adds one. In the Windows file you will still find the name `ws2_32.dll`, because
  Go's own file code mentions it. It is never loaded, and a test checks that too.
- **Change anything.** It closes nothing and deletes nothing except its own record.
  Disks are asked for their counters without the right to read or write them.
  It does not add itself to the startup programs either; it prints the commands instead.
- **Ask for administrator rights.**
- **Remember private things.** The record holds program names and numbers. No
  command lines, window titles or file names. It takes at most 20 MB on your
  computer, and `lagbox forget` removes it. Next to it is a small file with your
  settings, such as the language.

It is written in Go with the standard library only, so there is no other code to trust.

## How well does it work?

A computer is made slow on purpose, in random order, and lagbox has to name the cause
and the program without being told. Some of the tests are traps: half of the cores at
work, which is not a problem; a program that moves gigabytes through memory while
another one fills the disk; two things going wrong at once.

| | |
|---|---|
| Windows, a desktop computer in daily use, with congested memory | 8 of 8 |
| Linux, 2 processors and a disk as slow as an old hard drive | 10 of 10 |
| Linux, 4 processors and a cheap SSD | 10 of 10 |
| Linux, no swap space | 10 of 10 |
| Windows, a rented computer with 2 processors and 8 GB, with full memory | 5 of 5 |
| macOS, a rented Mac with 14 GB, without the disk tests | 5 of 5 |

The Linux ones are small virtual machines (`test/vm`), so that the memory can be filled
until it really spills onto the disk. Nobody should do that to a computer in use, so on
Windows and macOS it happens on rented machines that are thrown away afterwards.

The first versions got 4 of 8 and 3 of 6, and every wrong answer became a test. All of
these are clear cases, though, made on purpose. Heat, weak batteries and
real games are still to come.

Recording costs about 0.6 % of one core and 33 MB of memory, or 45 MB with the window. In
Task Manager it can look like more, because Windows estimates the time of programs that wake up only briefly.

## Status

Windows, Linux and macOS work. macOS is the youngest: there, lagbox cannot see the disk or
the total processor load, and it tells you so. It has been tried on one kind of Mac only.

Download it from the [releases](https://github.com/alzmqp00/lagbox/releases), or build it:

    go install github.com/alzmqp00/lagbox/cmd/lagbox@latest

`release.sh` builds the files of a release. The same source and the same Go version
give the same bytes, so you can check that a download was made from this code.

If it blames the wrong program, please open an issue with the output of
`lagbox -json`. Those reports are the most useful thing you can send. The output holds
the names of your busiest programs, so look at it before you post it.
