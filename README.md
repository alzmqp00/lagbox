# lagbox

Your computer is slow. This tells you why, in one sentence.

```
$ lagbox

  Your computer is out of memory.

  llama-server holds 8.1 GB of 16 GB. Windows has to use the disk as
  extra memory, which is many times slower.

  Close llama-server. That gives back up to 8.1 GB.

  memory free            212 MB of 16 GB   normal: over 10 %
  read back from disk    2400 pages/s      normal: near 0
```

And when the lag is already over:

```
$ lagbox back 10m

  17:20, for 30 seconds

  ffmpeg was using your whole processor.

  It kept 11 of 16 cores busy, so everything else got what was left.
```

For the second one, leave `lagbox record` running. It works like the black box
in a plane: it keeps the last day and throws away the rest. `lagbox startup` shows
how to start it whenever you log in, and how to undo that.

## Why

A program filled the memory of my computer until almost nothing worked. Task
Manager had all the numbers and none of the answer. Finding the culprit took
several commands and knowing what "commit charge" means. That should be one word.

## What it can tell apart

- memory is full and spills onto the disk
- the disk cannot keep up
- one program takes the whole processor
- many programs share it
- the processor is full, but nothing has to wait for it
- the graphics card is full (Windows)
- a program has stopped responding although the computer is fine (Windows)
- the processor was slowed down by heat or power saving
- the computer is fine, but one program is stuck on a single core
- nothing is overloaded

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

## What it cannot see yet

- the graphics card on Linux and macOS
- a window that does not respond, on Linux and macOS
- the network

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
| Windows, a desktop computer in daily use | 7 of 7 |
| Linux, 2 processors and a disk as slow as an old hard drive | 10 of 10 |
| Linux, 4 processors and a cheap SSD | 10 of 10 |
| Linux, no swap space | 10 of 10 |

The Linux ones are small virtual machines (`test/vm`), so that the memory can be filled
until it really spills onto the disk. Nobody should do that to a computer in use, which
is why this case is missing on Windows.

The first versions got 4 of 8 and 3 of 6, and every wrong answer became a test. All of
these are clear cases, though, made on purpose. Heat, weak batteries, real games and
macOS are still to come.

Recording costs about 0.2 % of one core and 22 MB of memory.

## Status

Windows and Linux work. macOS is written but has not been tested on a real machine yet.
There, lagbox cannot see the disk or the total processor load, and it tells you so.

    go build ./cmd/lagbox

`release.sh` builds the files of a release. The same source and the same Go version
give the same bytes, so you can check that a download was made from this code.

If it blames the wrong program, please open an issue with the output of
`lagbox -json`. Those reports are the most useful thing you can send. The output holds
the names of your busiest programs, so look at it before you post it.
