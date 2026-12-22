#!/usr/bin/env bash
# Writes the manifests of one release: bash packaging/fill.sh v0.1.0 [SHA256SUMS]
# The hashes come from SHA256SUMS, by default the one that release.sh wrote. To describe
# a published release, give the file that was downloaded from it. The result goes into
# dist/packaging. Nothing is uploaded or submitted.
set -euo pipefail
tag=${1:?"which version? for example v0.1.0"}
here=$(cd "$(dirname "$0")" && pwd)
sums=${2:-$here/../dist/release/SHA256SUMS}
out=$here/../dist/packaging
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "a version looks like v0.1.0, not $tag" >&2; exit 1; }
[ -f "$sums" ] || { echo "there is no $sums; run release.sh first or give the file" >&2; exit 1; }

replace=(-e "s/@VERSION@/${tag#v}/g")
for target in windows_amd64 windows_arm64 linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do
  name=lagbox-${target%_*}-${target#*_}
  [ "${target%_*}" = windows ] && name=$name.exe
  hash=$(awk -v name="$name" '{ sub(/\r$/, "") } $2 == name || $2 == "*" name { print $1 }' "$sums")
  [[ $hash =~ ^[0-9a-f]{64}$ ]] || { echo "$sums has no hash for $name" >&2; exit 1; }
  replace+=(-e "s/@SHA256_$(tr a-z A-Z <<< "$target")@/$hash/g")
done

rm -rf "$out"
for file in "$here"/winget/*.yaml "$here"/scoop/*.json "$here"/homebrew/*.rb; do
  to=$out/${file#"$here"/}
  mkdir -p "$(dirname "$to")"
  sed "${replace[@]}" "$file" > "$to"
done
echo "written to dist/packaging for $tag"
