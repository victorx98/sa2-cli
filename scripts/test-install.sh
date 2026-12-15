#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

case "$(uname -s)-$(uname -m)" in
  Darwin-arm64) platform=darwin-arm64 ;;
  Darwin-x86_64) platform=darwin-amd64 ;;
  Linux-x86_64) platform=linux-amd64 ;;
  *) echo 'Skipping installer test on unsupported platform'; exit 0 ;;
esac

mkdir -p "$tmp/release" "$tmp/package" "$tmp/bin"
version=$(sed -n 's/^version=${SA2_VERSION:-\(v[^}]*\)}$/\1/p' "$root/install.sh")
test -n "$version"
cat > "$tmp/package/sa2" <<EOF
#!/bin/sh
echo '$version'
EOF
asset="sa2_${version}_${platform}.tar.gz"
tar -czf "$tmp/release/$asset" -C "$tmp/package" sa2
if command -v shasum >/dev/null 2>&1; then
  hash=$(shasum -a 256 "$tmp/release/$asset" | awk '{ print $1 }')
else
  hash=$(sha256sum "$tmp/release/$asset" | awk '{ print $1 }')
fi
printf '%s  %s\n' "$hash" "$asset" > "$tmp/release/checksums.txt"
SA2_RELEASE_BASE="file://$tmp/release" SA2_INSTALL_DIR="$tmp/bin" sh "$root/install.sh"
test "$("$tmp/bin/sa2" --version)" = "$version"
test "$("$tmp/bin/sa2-cli" --version)" = "$version"

printf '%064d  %s\n' 0 "$asset" > "$tmp/release/checksums.txt"
if SA2_RELEASE_BASE="file://$tmp/release" SA2_INSTALL_DIR="$tmp/bin" sh "$root/install.sh" >"$tmp/out" 2>&1; then
  echo 'Installer accepted an incorrect checksum' >&2
  exit 1
fi
grep -q 'SHA-256 mismatch' "$tmp/out"
test "$("$tmp/bin/sa2" --version)" = "$version"
test "$("$tmp/bin/sa2-cli" --version)" = "$version"
