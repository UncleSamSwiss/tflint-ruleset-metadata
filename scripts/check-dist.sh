#!/usr/bin/env bash
# Checks that GoReleaser's dist/ has the layout `tflint --init` installs from:
# one tflint-ruleset-metadata_<os>_<arch>.zip per target holding only the binary,
# a checksums.txt that lists every zip, and static binaries built with the Go on PATH
# (the dev shell's: run it inside nix develop, like GoReleaser).
# Signatures are not checked here: the release is verified through a GitHub artifact
# attestation of checksums.txt (docs/adr/0004-release-signing-with-artifact-attestations.md).
# Usage: scripts/check-dist.sh [dist-dir]   (needs go, unzip, sha256sum; run from the repo root)
set -euo pipefail

dist=${1:-dist}
name=tflint-ruleset-metadata
targets="darwin_amd64 darwin_arm64 linux_386 linux_amd64 linux_arm linux_arm64 windows_386 windows_amd64 windows_arm64"
want_go=$(go env GOVERSION)
# GoReleaser's .Version (tag without the leading "v"), read from dist/metadata.json if present.
want_version=$(sed -n 's/.*"version":"\([^"]*\)".*/\1/p' "$dist/metadata.json" 2>/dev/null || true)
failed=0
fail() { echo "FAIL: $*" >&2; failed=1; }

[ -f "$dist/checksums.txt" ] || { echo "FAIL: $dist/checksums.txt missing" >&2; exit 1; }
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

for t in $targets; do
  zip="${name}_${t}.zip"
  if [ ! -f "$dist/$zip" ]; then fail "$zip missing"; continue; fi

  sum=$(sha256sum "$dist/$zip" | cut -d' ' -f1)
  grep -qx "$sum  $zip" "$dist/checksums.txt" || fail "$zip not listed in checksums.txt with its sha256"

  bin=$name
  case $t in windows_*) bin=$name.exe ;; esac
  contents=$(unzip -Z1 "$dist/$zip")
  [ "$contents" = "$bin" ] || fail "$zip should hold only $bin, holds: $contents"

  unzip -q -o "$dist/$zip" -d "$tmp/$t"
  info=$(go version -m "$tmp/$t/$bin")
  echo "$info" | grep -q $'build\tCGO_ENABLED=0' || fail "$t: not built with CGO_ENABLED=0"
  got_go=$(echo "$info" | head -1 | awk '{print $2}')
  [ "$got_go" = "$want_go" ] || fail "$t: built with $got_go, want $want_go"
  if [ -n "$want_version" ]; then
    # -trimpath drops -ldflags from the build info, so look for the string in the binary.
    grep -qaF "$want_version" "$tmp/$t/$bin" || fail "$t: version $want_version not embedded (-X main.version)"
  fi
done

[ "$failed" = 0 ] && echo "OK: $dist matches what tflint --init expects"
exit $failed
