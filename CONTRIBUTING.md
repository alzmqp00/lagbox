# Contributing

## Build and test

You need the Go version in `go.mod`, or a newer one, and bash (Git Bash on Windows).

    go build ./cmd/lagbox
    bash check.sh

`check.sh` checks the formatting, runs `go vet` for Windows, Linux and macOS, and runs
the tests. Some tests measure the computer that they run on, and on Windows some open
windows for a moment.

### Tests that make the computer slow

    bash test/induce/run.sh

This causes real slowdowns, one after the other, and checks that lagbox names each one.
It takes all processor cores, writes a test file of up to 1 GB to the temporary folder
many times over, moves a lot of data in memory and opens a window that hangs. Save your
work first and do not use the computer meanwhile. It builds into `dist/`.

Two causes run only when you name them, because other programs can fail or be ended:
`memory` fills all of the memory, and `promise` uses up the virtual memory of Windows.
Use them only on a computer that nobody needs.

    bash test/induce/run.sh 1 memory

`test/induce/loss.sh` changes the network settings of Linux with `sudo`. It is for a
rented computer.

### Tests in a virtual machine

    bash test/vm/run.sh

This runs the same kind of test in a small virtual machine inside a container, so that
memory can be filled without harm. It needs Docker and KVM, and downloads a Debian
image and a Linux kernel the first time.

## Reporting a wrong answer

This is the most useful thing you can send. Please include:

- what lagbox said: "File, Copy report" in the window, or `lagbox -json` in the terminal
  (`lagbox back 10m -json` if the slowdown is over);
- what was really going on, as far as you know;
- the system and its version, and the output of `lagbox -version`.

The report holds program names. Read it before you post it.

## Adding a language

A language is one new file in `internal/speak`, such as `japanese.go`: the help, the
sentences of the answers and the words of the window, and `add` in `init`. A tag that is
not yet in `order` in `speak.go` has to be added there. Run `go test ./internal/speak`:
the tests name the sentences and words that are missing.
Please say whether you are a native speaker.

## Adding a cause

1. Measure it first. `go run ./cmd/raw` prints what lagbox can see. Find the number that
   changes when the computer is slow for this reason, and stays put when it is not.
2. Cause it on purpose, if that can be done safely, and add it to `test/induce`.
3. Add the rule to `internal/diagnose`, with a test that uses the numbers you measured.
   `rank.go` there decides which of several causes comes first.
4. Add its sentences to every language.
5. Add a line to [docs/causes.md](docs/causes.md), and say there whether it was measured
   or only comes from what the system reports.

## What will not be accepted

- A dependency. lagbox uses the Go standard library only.
- Anything that uses the network.
- Anything that changes the computer: ending programs, changing settings, cleaning up.
- Anything that needs administrator rights.
- A guess without a measurement. A wrong culprit is worse than none.

Security problems go [another way](SECURITY.md#reporting-a-vulnerability).
