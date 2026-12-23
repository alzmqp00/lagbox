# How lagbox decides, and how well it works

## A busy computer is not always a slow one

While the processor is full, lagbox does a piece of work that takes 10 milliseconds, twice a
second, and measures how much longer it takes than usual. During a build with 14 busy threads
on a processor with 16, that was 1.1 times as long, and nobody would have noticed. With 20
threads it was 6 times as long.

For memory, lagbox looks at whether programs have to stand still until something has come back
from the disk. The amount of free memory alone can mislead: on a computer with 8 GB, a program
that needed 10 GB brought everything to a halt while Windows still reported 13% of the memory
as free.

[causes.md](causes.md) lists every cause, how lagbox recognises it, and whether that has been
tested.

## The tests

A script slows a computer down in random order, and lagbox has to name the cause and the
program without being told. Some tests are traps. For example, half of the cores are at work,
which is no problem, or one program moves gigabytes through memory while another one fills the
disk.

| Computer | Right answers |
|---|---|
| Windows 11 desktop computer in daily use | 10 of 10 |
| Windows Server, 2 processors, 8 GB, including full memory | 7 of 7 |
| Linux, 2 processors, a disk as slow as an old hard disk | 10 of 10 |
| Linux, 4 processors, a cheap SSD | 10 of 10 |
| Linux without swap space | 10 of 10 |
| macOS, including full memory | 7 of 7 |

These slowdowns were caused on purpose and are clear cases. Real ones can be less clear. Heat,
power limits and weak chargers have only been tested with invented numbers so far, because that
takes a hot laptop. The first versions of lagbox got 4 of 8 and 3 of 6 right, and every wrong
answer has become a test.

[GitHub runs the tests](https://github.com/alzmqp00/lagbox/actions/workflows/test.yml) on
Windows, Ubuntu and macOS after every change, with the full output. The Linux machines come from
`test/vm`, and `bash test/induce/run.sh` runs the tests on your own computer. It leaves out the
one that fills the memory unless you name it.

## Where it has been tried

lagbox has been tried on Windows 11, also on ARM, on Windows Server 2022 and 2025, on Ubuntu,
Debian 13 and macOS 26. Nobody has tried it on Windows 10 yet. Go 1.27 needs
[Windows 10 or later, or macOS 13 or later](https://go.dev/wiki/MinimumRequirements).

## What it costs

Recording takes less than 1% of one processor core and about 20 MB of memory, or 30 MB with the
window. A day of the record takes about 3 MB, and it never grows beyond 20 MB.
