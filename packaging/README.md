# Packages

Manifests for winget, Scoop and Homebrew. None has been submitted. They name files of a
release, so they work only after the repository is public and that release is published.

Download `SHA256SUMS` from the release, then fill in the version and the hashes:

    bash packaging/fill.sh v0.1.0 path/to/SHA256SUMS

The result is in `dist/packaging`.

- **winget**: check with `winget validate --manifest dist/packaging/winget`. To try it, an
  administrator has to run `winget settings --enable LocalManifestFiles` once, and then
  `winget install --manifest dist/packaging/winget` works. Then send a pull request to
  [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs) that adds the three
  files in `manifests/a/alzmqp00/lagbox/0.1.0/`. Microsoft asks for its contributor
  agreement.
- **Scoop**: put `lagbox.json` into the `bucket` folder of a repository of your own, for
  example `alzmqp00/scoop-bucket`. Users add the bucket and install. The main buckets of
  Scoop have their own rules for what they take.
- **Homebrew**: put `lagbox.rb` into the `Formula` folder of a repository named
  `alzmqp00/homebrew-tap`. Users then run `brew install alzmqp00/tap/lagbox`. The main
  Homebrew repository builds from source and has its own rules, so this formula is not
  meant for it.
