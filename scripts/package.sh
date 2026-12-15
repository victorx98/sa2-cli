#!/bin/sh
set -eu
case "${SA2_PLATFORM:?}" in
  windows-amd64) binary=sa2.exe; installer=install.ps1 ;;
  linux-amd64|darwin-amd64|darwin-arm64) binary=sa2; installer=install.sh ;;
  *) echo "Unsupported platform: $SA2_PLATFORM" >&2; exit 1 ;;
esac
cp "scripts/$installer" "dist/$installer"
tar -czf "dist/sa2_${SA2_VERSION:?}_${SA2_PLATFORM}.tar.gz" -C dist "$binary" "$installer"
