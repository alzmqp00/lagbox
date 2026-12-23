# lagbox: find out why your computer is slow

**English** · [繁體中文](README.zh-TW.md)

Your computer freezes for a minute. You open Task Manager, and everything looks normal again.

lagbox runs in the background and records what happens. When your PC has been slow, lagged or frozen,
open it to see which program was the cause and what you can do about it.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/window-dark.png">
  <img src="docs/window.png" width="847" alt="The window of lagbox. At the top: Your computer was out of memory. Node.js needed 14 GB of the 16 GB in this computer. Below it an hour of processor, memory and disk use with the slow moments marked, and a list of them.">
</picture>

<sub>The picture shows sample data.</sub>

## Download

**Windows:** [Download lagbox](https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-windows-amd64.exe)
and double-click the file. If Windows shows a blue warning, choose "More info" and then "Run anyway".

<details>
<summary><b>macOS and Linux</b></summary>

On a Mac with an Apple processor, paste this into the terminal:

    curl -L -o lagbox https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-darwin-arm64
    chmod +x lagbox
    ./lagbox

For another computer, replace `lagbox-darwin-arm64` in the address:

| System | File |
|---|---|
| macOS, Intel processor | `lagbox-darwin-amd64` |
| Linux | `lagbox-linux-amd64` |
| Linux on ARM | `lagbox-linux-arm64` |

</details>

<details>
<summary><b>Windows on ARM, building it yourself, and removing it</b></summary>

All files are on the [releases page](https://github.com/alzmqp00/lagbox/releases). The one for Windows
on ARM is `lagbox-windows-arm64.exe`. [docs/verify.md](docs/verify.md) explains how to check a download.

With Go 1.27 or later you can build lagbox yourself:

    go install github.com/alzmqp00/lagbox/cmd/lagbox@latest

To remove lagbox, delete the file and the folder that `lagbox help` names in its last line.

</details>

## How to use it

When you open lagbox, it checks your computer and shows the result after a few seconds.

Then minimise the window. lagbox keeps recording next to the clock. When your computer slows down,
the graph marks that time in colour: yellow for slight, orange for noticeable, and red for severe.
Click on a coloured area to see what caused it.

The record goes back 24 hours. To run lagbox every day, choose "Start at login" in the File menu.

## What it can find

- **High memory usage**, and which program uses most of it.
- **High CPU usage**, also when hundreds of small programs run for less than a second each.
- **A disk at 100%** that cannot keep up, and a disk that is nearly full or about to fail.
- **Windows antivirus** that is checking files while you copy or build something.
- **Overheating or a power limit** that slows the processor down.
- **A program that is not responding.**
- **A graphics card** that is fully used, or whose memory is full.
- **Network ports** that have run out, so new connections fail.

lagbox also explains the names that puzzle people in Task Manager:

| In Task Manager | What it is |
|---|---|
| Antimalware Service Executable, `MsMpEng.exe` | Windows antivirus |
| `vmmem`, `vmmemWSL` | WSL, which Docker uses too |
| `TiWorker.exe` | Windows Update |
| `SearchIndexer.exe` | Windows Search |
| `CompatTelRunner.exe` | Windows telemetry |

This is what it said while a folder with thousands of small files was being copied:

> **Windows antivirus is checking the files that cp uses.** The checks keep 7 of 16 cores
> busy, and a program that opens a file has to wait until its check is complete.

[The full list](docs/causes.md) explains how lagbox recognises each cause. If a website or your
internet connection is slow, the cause is outside your computer, and lagbox will not find it.

## In a terminal

`lagbox` also works in a terminal, on every system. Here a Node.js build runs out of memory on a
small server:

<img src="docs/demo/lagbox.svg" width="800" alt="Somebody types lagbox. After a few seconds it answers: Your computer is out of memory. Node.js needs most of it. Later, when everything is fine again, lagbox back 10m says what had happened.">

    lagbox               check the computer now
    lagbox live          watch it, with graphs and a list of slowdowns
    lagbox record        record until you press Ctrl+C
    lagbox back 10m      what happened in the last ten minutes
    lagbox at 14:32      what happened around that time
    lagbox help          everything else

## More

- [How lagbox decides, and the results of its tests](docs/how-it-works.md)
- [What lagbox reads and what it stores](SECURITY.md)
- [Report a wrong answer](https://github.com/alzmqp00/lagbox/issues/new?template=wrong-answer.yml)
- [Work on the code](CONTRIBUTING.md)

lagbox is free and open source, under the [MIT license](LICENSE). The window speaks nine languages.
