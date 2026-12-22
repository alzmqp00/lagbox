# lagbox

Your computer is slow. This tells you why, in one sentence.

<img src="docs/demo/lagbox.svg" width="800" alt="Somebody types lagbox. After three seconds it answers: Your computer is out of memory. Node.js holds most of it. Later, when everything is fine again, lagbox back 10m says what had happened.">

<sub>Real output. A Node.js build filled a small server with 1 GB of memory, a virtual one: [docs/demo](docs/demo).</sub>

It runs on Windows, Linux and macOS, is a single file, and needs no administrator rights.
It answers in English or, where the computer does, in Traditional Chinese
([中文說明](README.zh-TW.md)). Another language is one list of sentences in
[internal/speak](internal/speak), and a test tells which ones are missing.

## The black box

The second half of the picture is the point of the name. By the time you open Task
Manager, the lag is over and every number looks fine. So leave this running:

    lagbox record

It works like the black box in a plane: it keeps the last day and throws away the rest.
Later you ask:

    lagbox back 10m      what went wrong in the last ten minutes?
    lagbox at 14:32      what went wrong around that time?

Windows keeps a diary of its own, which hardly anybody reads. `lagbox events` picks out
the few lines that matter: overheating, blue screens, disk errors, sudden stops.

`lagbox startup` shows how to start the recording whenever you log in, and how to undo
that.

Not a friend of terminals? On Windows, double-click it. The window answers, stays open and
remembers. After the next lag, press Enter in it.

## Why

It began with a computer on which almost nothing worked any more. A program had filled
the memory. Task Manager showed all of the numbers and none of the answer: finding the
culprit took several commands and knowing what "commit charge" means. That should take
one word.

## What it can tell apart

- memory is full and pages go back and forth to the disk, also while some of it still
  counts as free
- the way between processor and memory is jammed: the processor looks half idle, and
  everything is slow anyway
- the disk cannot keep up, and whether it is too hot, too full or an old hard drive
- one program takes the whole processor
- many programs share it
- the processor is full, but nothing has to wait for it
- the graphics card is full (Windows)
- a program has stopped responding although the computer is fine (Windows)
- the processor was slowed down: by heat, a power limit, a setting or a weak charger
- the computer is fine, but one program is stuck on a single core
- nothing is overloaded

That is the short list. [docs/causes.md](docs/causes.md) has all of them, how lagbox
recognises each one, which ones were tested on purpose, and which ones it cannot see.

If the numbers do not point anywhere, it says that. A wrong culprit is worse than
none, and every answer shows the numbers behind it.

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

It tells you the factor. Below 1.8 it says that you may hardly notice.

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
  It does not even add itself to the startup programs; it prints the commands, and
  you decide.
- **Ask for administrator rights.**
- **Remember private things.** The record holds program names and numbers. No
  command lines, window titles or file names. It stays below 20 MB on your
  computer, and `lagbox forget` removes it.

It is written in Go with the standard library only, so there is no other code to trust.

## How well does it work?

A computer is made slow on purpose, in random order, and lagbox has to name the cause
and the program without being told. Some of the tests are traps: half of the cores at
work, which is not a problem; a program that moves gigabytes through memory while
another one fills the disk; two things going wrong at once.

| | |
|---|---|
| Windows, a desktop computer in daily use, with a jam on the way to memory | 8 of 8 |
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

Recording costs about 0.6 % of one core and 33 MB of memory. In Task Manager it can look
like more, because Windows estimates the time of programs that wake up only briefly.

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
