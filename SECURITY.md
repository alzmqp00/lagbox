# Security

This page says what lagbox does to a computer and what it does not do. Each point names
the code or the test that shows it, so that you can check it yourself. `bash check.sh`
runs the tests. A test only shows what it looks for, so the limits are listed too.

## What it does not do

**It does not use the network.** No package for networking is linked into the program.

- `TestPromises` in `cmd/lagbox/promise_test.go` lists everything that is linked in on
  Windows, Linux and macOS. It fails on `net`, on anything below `net/`, and on anything
  that is neither the Go standard library nor lagbox itself.
- `TestOurCodeOnlyLooks` in the same file searches the code of lagbox for the socket
  calls of package `syscall` and for the names of the Windows network libraries.
- `TestOnlyKnownLibraries` lists the libraries of the system that lagbox may open. On
  macOS, where one library holds nearly everything, it lists every function by name, and
  the two that are bound before the program starts.
- The name `ws2_32.dll`, the network library of Windows, is in the Windows file, because
  Go's own file code mentions it. `TestNetworkLibraryIsNotLoaded` in
  `cmd/lagbox/promise_windows_test.go` runs a check and fails if the library was loaded,
  and `TestTheWindow` in `internal/window` does the same after it has used the window.

The performance counters and the event log that lagbox reads are those of the local
computer. The counters include how many TCP packets were sent and sent again. lagbox
never sees what is in them.

Every new connection needs a free port, and Windows can run out of them. So lagbox asks
Windows which ports are in use and by which program (`GetExtendedTcpTable` and
`GetExtendedUdpTable` in `internal/sample/ports_windows.go`). The answer also contains
addresses. lagbox counts the rows and keeps only the numbers.

**It does not start, stop or open other programs.** `os/exec` is not linked in
(`TestPromises`), and `TestOurCodeOnlyLooks` fails on calls that start, end or open a
process.
`lagbox startup` only prints commands for you to run (`cmd/lagbox/startup.go`).

**It does not ask for administrator rights.** The manifest inside the Windows program
says `asInvoker` (`cmd/resource/lagbox.manifest`), and
`TestResourcesAreFromTheSource` checks that the file which is built in was made from
that manifest. Nothing needs to be installed, and there is no driver and no service. If
you start it as an administrator, it has those rights, and there is no reason to do so.

**It does not change your settings or add itself to the startup programs.** It writes no
registry value. "Start at login" in the window and `lagbox startup` only explain how you can
do that yourself. It asks two things of Windows for its own process only: not to be moved
to the slow cores (`internal/sample/sample_windows.go`), and, while it records, to keep
up to 48 MB of itself in memory (`internal/sample/stay_windows.go`).

## What it writes

Only the record and the settings, both in one folder:

| system  | folder |
|---------|--------|
| Windows | `%LocalAppData%\lagbox` |
| Linux   | `$XDG_CACHE_HOME/lagbox`, or `~/.cache/lagbox` |
| macOS   | `~/Library/Caches/lagbox` |

| file | contents |
|------|----------|
| `box-*.jsonl` | the record: one line about every five seconds while lagbox records |
| `box-*.jsonl.gz` | the older parts of the record, packed; `gunzip` makes them readable |
| `box-*.jsonl.gz.new` | exists for a moment while a part is being packed |
| `lock` | empty; it keeps a second recorder out |
| `settings.json` | language, light or dark, and how the window behaves |
| `settings.json.new` | exists for a moment while the settings are saved |

The window and `lagbox live` record while they are open, and `lagbox record` does nothing
else. A single `lagbox` check writes nothing to the record.

**Size.** All files of the record together stay below 20 MiB (`maxSize` in
`internal/recorder/recorder.go`, `TestNeverGrowsPastItsLimit`). A whole day usually takes 2 to
4 MB.

**Age.** A file is removed when everything in it is more than 24 hours old, but only at
the moment a new file is started. So the oldest entries can be somewhat older than a
day, and they stay as long as lagbox does not record.

**Rights.** lagbox creates the folder with mode 0700 and the files with mode 0600. Linux
and macOS apply that. Windows ignores it: the files get the rights of your local
application data folder, which normally means you, the system account and
administrators.

**Deleting.** `lagbox forget`, or "Delete the record" in the window, removes the record.
It removes only the files of a record, `box-*.jsonl*` and `lock`
(`TestForgetDeletesOnlyItsOwnFiles`), and leaves `settings.json`. Delete the folder to remove everything.

Outside this folder, "Copy report" in the window puts a text on the clipboard. Windows
itself remembers some things about any program, such as the icon next to the clock.

## What the record holds

Numbers about the processor, memory, disks, graphics card and network packets, what the
disk and the power settings say about themselves, and the names of busy programs, with the
program that started them, including those that stopped responding or are stuck. While
network ports are getting scarce, also how many of them each program holds
(`Snapshot` in `internal/sample/sample.go`, `Deep` in `internal/sample/deep.go`).

It does not hold command lines, window titles, the files or addresses a program has
open, the folder a program is in, user names or the computer's name. lagbox does not
read window titles or command lines. To find a window that does not respond, it asks
Windows about the window and the process it belongs to
(`internal/sample/windows_windows.go`). On Linux, to find out which of your programs use
the graphics card, it looks at where your own processes' open files point and keeps only
those that lead to a graphics device (`findHolders` in
`internal/sample/graphics_linux.go`). Nothing about other files is stored.

`lagbox -json` and "Copy report" also contain program names. Read them before you send
them to somebody.

## The Windows event log

`lagbox events`, `lagbox live`, the plain check and the window read the System and
Application logs, which an ordinary user may read. They only query (`EvtQuery`, `EvtNext`, `EvtRender`)
and ask for a fixed list of event numbers (`internal/notes/notes_windows.go`).

A log entry can name users, the computer and full paths. Only chosen fields are copied
out: the name of a program or driver without its folder, a disk number, a drive letter,
the maker and model number of a device, an error code and times
(`internal/notes/notes.go`, `TestNothingPrivateGetsOut`). None of it goes into the
record.

## Disks

To read its counters and health, a disk is opened with no access right at all: neither
reading nor writing (`CreateFile(name, noAccess, ...)` in
`internal/sample/disk_windows.go` and `deep_windows.go`). `TestOurCodeOnlyLooks` fails
if a file that names a disk opens it in another way. lagbox then asks for counters and
properties with `DeviceIoControl`.

## Functions of the system without a promise

Some things are only available through functions that Microsoft does not document for
ordinary programs, or says may change. A change in Windows could make a value wrong or
missing, or in the worst case stop lagbox.

| function | what for |
|----------|----------|
| `NtQuerySystemInformation`, `NtQuerySystemInformationEx` | the process table, the time of each processor, paging, interrupts and the page file, all in one question and without opening any process |
| `D3DKMTEnumAdapters2`, `D3DKMTOpenAdapterFromLuid`, `D3DKMTQueryAdapterInfo`, `D3DKMTCloseAdapter` | the memory and temperature of the graphics card; they are meant for graphics drivers and their tools |
| `uxtheme.dll` ordinals 133, 135 and 136, which have no names | dark menus, buttons and lists in the window (`internal/window/dark_windows.go`); they affect only lagbox |
| window messages `0x91` and `0x92` | painting the menu bar in the dark |

For the dark mode, lagbox also reads one registry value, the one that says whether you
chose dark apps.

On macOS most numbers come from three libraries of the system, which lagbox opens by their
full path: libSystem, CoreFoundation and IOKit (`internal/sample/library_darwin.go`). It
asks them for counters of the processor, memory, disks and graphics chip, and for the level
of heat. It asks the kernel about processes with the `proc_info` call,
the one that Apple's own library uses (`internal/sample/sample_darwin.go`).

## Limits

- Anybody who can read your files can read the record. It is not encrypted. It shows
  which programs were busy and when.
- A program chooses its own name. A name can mislead, or contain something private.
  Characters that could control a terminal are removed (`Printable` in
  `internal/sample/names.go`).
- A program that runs as you can change the record, the settings or lagbox itself.
- Deleting does not overwrite. Backups may still have the files.
- If your profile folder is on a network share, the record is written there.
- lagbox loads most Windows libraries from the system folder by their full path. Windows
  may load further libraries for them by its own rules, so keep `lagbox.exe` in a folder
  that other people cannot write to.
- The released files are not signed. See [docs/verify.md](docs/verify.md) for how to
  check a download.
- The tests that search the code catch mistakes. They would not stop somebody who wants
  to hide something, so read the changes if that matters to you.

## Reporting a vulnerability

Please do not open a public issue. Use GitHub's private vulnerability reporting: open the
[Security tab](https://github.com/alzmqp00/lagbox/security) of the repository and choose
"Report a vulnerability". Only the maintainer sees the report.

Say which version and system you use, what somebody could do, and how to reproduce it.
One person maintains lagbox in spare time, so there is no promised response time.
Fixes go into a new release.
