#!/bin/sh
set -eu
if [ "$#" -gt 1 ] || { [ "$#" -eq 1 ] && [ "$1" != "--no-skills" ]; }; then
  echo "Usage: sh install.sh [--no-skills]" >&2
  exit 2
fi
src=$(CDPATH='' cd -P "$(dirname "$0")" && pwd)
bin="${HOME:?}/.local/bin"
mkdir -p "$bin"
if [ -d "$bin/sa2" ]; then
  echo "$bin/sa2 is a directory" >&2
  exit 1
fi
tmp=$(mktemp "$bin/.sa2.XXXXXXXX")
trap 'rm -f "$tmp"' EXIT
cp "$src/sa2" "$tmp"
chmod 755 "$tmp"
"$tmp" --version
mv -f "$tmp" "$bin/sa2"
if [ "$#" -eq 0 ]; then
  "$bin/sa2" skills install
fi
echo "Installed $bin/sa2"
case ":$PATH:" in
  *":$bin:"*) ;;
  *) echo "Add $bin to PATH to run sa2 by name." ;;
esac
