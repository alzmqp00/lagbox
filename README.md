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
lagbox also measures the lag itself. Ten times a second it asks to be woken up, and
looks at how late that happens:

| what the computer was doing           | late by |
|---------------------------------------|--------:|
| a language model on half of the cores |  0.3 ms |
| the same, and compiling               |  0.7 ms |
| the same, and nearly full             |  1.3 ms |
| more work than cores                  |   11 ms |

It blames the processor only when programs wait 4 ms or longer.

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
  It does not even add itself to the startup programs; it prints the commands, and
  you decide.
- **Ask for administrator rights.**
- **Remember private things.** The record holds program names and numbers. No
  command lines, window titles or file names. It stays below 20 MB on your
  computer, and `lagbox forget` removes it.

It is written in Go with the standard library only, so there is no other code to trust.

## How well does it work?

`test/induce` makes a computer slow on purpose, in random order, and lagbox has to
name the cause without being told. There are six cases: a full processor, one full
core, a busy disk, a window that hangs, half of the cores at work (which is not a
problem), and nothing at all. The first version got 4 of 8 and the first run of the
harder set 3 of 6; now it gets 6 of 6.

These are clear cases, made on purpose, on one Windows computer. A full memory, heat
and other computers are still to come.

Recording costs about 0.2 % of one core and 22 MB of memory.

## Status

Windows works. Linux and macOS are written but have not been tested on a real
machine yet. On macOS, lagbox cannot see the disk or the total processor load, and
it tells you so.

    go build ./cmd/lagbox

`release.sh` builds the files of a release. The same source and the same Go version
give the same bytes, so you can check that a download was made from this code.

If it blames the wrong program, please open an issue with the output of
`lagbox -json`. Those reports are the most useful thing you can send.
