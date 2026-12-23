# lagbox

**English** · [繁體中文](README.zh-TW.md)

**Your computer freezes for a minute. You open Task Manager, and everything looks normal again.**

lagbox remembers what happened. It tells you in one sentence what slowed your computer down,
which program was responsible, and what you can do about it.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/window-dark.png">
  <img src="docs/window.png" width="847" alt="The window of lagbox. At the top: Your computer was out of memory. Node.js needed 14 GB of the 16 GB in this computer. Below it an hour of processor, memory and disk use with the slow moments marked, and a list of them.">
</picture>

<sub>The Windows version with an invented day. The numbers of its events were measured when the same
things were caused on purpose.</sub>

- **Easy to try.** It is a single file, and there is nothing to install.
- **Private.** It never uses the network. Its record stays on your computer.
- **Harmless.** It changes nothing, closes no program, and needs no administrator rights.
- **Free and open source.** It runs on Windows, macOS and Linux, and it speaks nine languages.

[Download](#download) ·
[What it can recognise](docs/causes.md) ·
[What it does to a computer](SECURITY.md)

## What it tells you

Task Manager shows numbers. lagbox tells you what they mean. The answers below are real, and
each slowdown was caused on purpose.

Copying a folder with thousands of small files was slow, although half of the processor was idle:

> **Windows antivirus is checking the files that cp uses.** The checks keep 7 of 16 cores
> busy, and a program that opens a file has to wait until its check is complete.

Eight threads moved large amounts of data. Task Manager showed a processor load of 62%, and none
of its other numbers looked unusual:

> **Memory cannot keep up with your programs.** Fetching data from memory takes about 4 times
> as long as usual.

Sometimes the computer is not the problem, and lagbox says so:

> **Nothing on this computer is overloaded.** If it still feels slow, the cause may be the
> network or the program itself. These cannot be checked here.

## Download

**Windows:** [Download lagbox](https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-windows-amd64.exe)
and double-click the file. Windows may warn you the first time, because the file is not signed.
You can [check the file](docs/verify.md) before you open it.

<details>
<summary><b>macOS and Linux</b></summary>

This is the command for a Mac with an Apple processor:

    curl -L -o lagbox https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-darwin-arm64
    chmod +x lagbox
    ./lagbox

For another computer, replace the last part of the address:

| System | File |
|---|---|
| macOS, Apple processor | `lagbox-darwin-arm64` |
| macOS, Intel processor | `lagbox-darwin-amd64` |
| Linux | `lagbox-linux-amd64` |
| Linux on ARM | `lagbox-linux-arm64` |

macOS blocks the file when a browser has downloaded it, because it is not signed.
[docs/verify.md](docs/verify.md) says how to open it then.

</details>

<details>
<summary><b>Windows on ARM, the terminal, or building it yourself</b></summary>

All files are on the page of [releases](https://github.com/alzmqp00/lagbox/releases). The one for
Windows on ARM is `lagbox-windows-arm64.exe`.

To use lagbox in a terminal on Windows, download it under a shorter name:

    curl.exe -L -o lagbox.exe https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-windows-amd64.exe
    .\lagbox

If you move the file to a folder of your `PATH`, you can type `lagbox` anywhere. With Go 1.27 or
later you can also build it yourself:

    go install github.com/alzmqp00/lagbox/cmd/lagbox@latest

</details>

**To remove lagbox,** delete the file and the folder that `lagbox help` names in its last line.

## Looking back

lagbox can only tell you about a time when it was running. On Windows, leave its window open or
minimise it, and it keeps recording next to the clock. When something slows your computer down,
the graph marks that moment. Click on it to see the cause.

The record covers the last 24 hours. It takes about 3 MB for each day, and lagbox itself needs
about 30 MB of memory. "Start at login" in the File menu explains how to run it every day.

## In a terminal

Type `lagbox`, and after about four seconds you have the answer. Here a Node.js build runs out of
memory on a small server:

<img src="docs/demo/lagbox.svg" width="800" alt="Somebody types lagbox. After a few seconds it answers: Your computer is out of memory. Node.js needs most of it. Later, when everything is fine again, lagbox back 10m says what had happened.">

    lagbox               check the computer now
    lagbox live          watch it, with graphs and a list of slowdowns
    lagbox record        record until you press Ctrl+C
    lagbox back 10m      what happened in the last ten minutes
    lagbox at 14:32      what happened around that time
    lagbox help          everything else

## What it cannot see

- a slow website or a slow internet connection
- a program that is slow by itself while the computer has nothing to do
- dropped frames in a game
- on macOS and Linux: a window that does not respond

[docs/causes.md](docs/causes.md) lists what lagbox recognises on each system.

## Is it right?

For a test, a script slows a computer down, and lagbox has to name the cause without being told.
It was right in all 54 cases on six different systems. Those were clear cases, and real ones can
be harder. Overheating has not been tested on a real hot laptop yet.
[How it decides](docs/how-it-works.md) explains the method and lists every result.

If it blames the wrong program, please
[report it](https://github.com/alzmqp00/lagbox/issues/new?template=wrong-answer.yml). Every wrong
answer becomes a test.

## Questions

**Why not just use Task Manager?** Task Manager shows far more detail about this moment. But you
have to know which number matters, and you have to look while it happens. lagbox is for everybody
who does not know that, or who was not looking.

**Is it safe to run?** lagbox cannot send anything, because it contains no code for the network.
It records names of programs and numbers, but no window titles, file names or command lines. It is
written in Go and uses only its standard library, so there is no other code that you would have to
trust. [SECURITY.md](SECURITY.md) names the test behind each of these points.

**Does it slow my computer down?** Hardly. It uses less than 1% of one processor core.

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) explains the tests and how to add a cause.

## License

[MIT](LICENSE)
