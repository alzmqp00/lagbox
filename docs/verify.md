# Checking a download

The released files are not signed with a certificate. You can still check that a file is
the one that was released, and that it was made from the source in this repository.
`v0.1.0` below stands for the version that you downloaded.

## 1. The checksum

Each release has a file `SHA256SUMS`. Put it next to your download.

On Linux:

    sha256sum -c SHA256SUMS --ignore-missing

On macOS:

    shasum -a 256 -c SHA256SUMS --ignore-missing

On Windows, in PowerShell, compare the output with the line in `SHA256SUMS`. The case of
the letters does not matter.

    Get-FileHash .\lagbox-windows-amd64.exe

This shows that the download is complete and unchanged. It does not show who made the
file, because somebody who could replace the file could replace the list too.

## 2. Building it again

The same source and the same Go version give the same bytes, so you can make the file
yourself and compare. Ask the downloaded file which version of Go made it:

    go version lagbox-windows-amd64.exe

Then build that release with that version, here 1.27.5. You need Git, Go and a shell with
`sha256sum`: on Windows, Git Bash.

    git clone https://github.com/alzmqp00/lagbox
    cd lagbox
    git checkout v0.1.0
    GOTOOLCHAIN=go1.27.5 bash release.sh v0.1.0
    cat dist/release/SHA256SUMS

`GOTOOLCHAIN` makes the `go` command download and use exactly that version. The version
name is part of the file, so give `release.sh` the same one as the release. Use Go from
go.dev: some Linux distributions change it.

The lines should be equal to those of the release. If they are not, please open an issue
with both lists and your system.

A program that you install with `go install` is built with other settings, so its bytes
differ.

## 3. The attestation of the build

GitHub can record which workflow, in which repository and from which commit, produced a
file. With [GitHub's command line tool](https://cli.github.com/):

    gh attestation verify lagbox-windows-amd64.exe -R alzmqp00/lagbox \
      --signer-workflow alzmqp00/lagbox/.github/workflows/release.yml \
      --source-ref refs/tags/v0.1.0

This works for releases that were built while the repository was public. It shows that
[release.yml](../.github/workflows/release.yml) built the file from that tag. It does not
say that the source is free of mistakes.

## When an antivirus program complains

This happens to unsigned programs, and to programs written in Go more than to others:
scanners see fewer of them and sometimes mistake their structure for something they
know. The [Go FAQ](https://go.dev/doc/faq#virus) says the same. A new file also has no
history yet, so Windows SmartScreen may say that the publisher is unknown.

macOS blocks an unsigned program that was downloaded with a browser. After you have checked
it as described above, allow it in a terminal:

    chmod +x lagbox-darwin-arm64
    xattr -d com.apple.quarantine lagbox-darwin-arm64

Or try to open it once, and then choose "Open Anyway" in System Settings, Privacy &
Security. A file that was downloaded with `curl` is not blocked.

A warning can also be right. So do not switch your protection off, and check first:

1. Is the file from the [releases](https://github.com/alzmqp00/lagbox/releases) of this
   repository?
2. Do the checksum and the attestation match (above)?
3. If in doubt, build it yourself and compare.

If all of that holds and the warning stays, report a false alarm to the maker of the
scanner. For Microsoft Defender this is the
[file submission page](https://www.microsoft.com/en-us/wdsi/filesubmission). Please also
open an issue here, with the name of the scanner and of the detection.
