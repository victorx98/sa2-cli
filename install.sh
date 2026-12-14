#!/bin/sh
set -eu

version=${SA2_VERSION:-v0.1.5-rc.1}
release_base=${SA2_RELEASE_BASE:-https://github.com/victorx98/sa2-cli/releases/download/$version}
install_dir=${SA2_INSTALL_DIR:-${HOME}/.local/bin}

case "$(uname -s)-$(uname -m)" in
  Darwin-arm64) platform=darwin-arm64 ;;
  Darwin-x86_64) platform=darwin-amd64 ;;
  Linux-x86_64) platform=linux-amd64 ;;
  *) printf 'Unsupported platform: %s\n' "$(uname -s)-$(uname -m)" >&2; exit 1 ;;
esac

command -v curl >/dev/null 2>&1 || { echo 'curl is required' >&2; exit 1; }
command -v tar >/dev/null 2>&1 || { echo 'tar is required' >&2; exit 1; }

asset="sa2_${version}_${platform}.tar.gz"
tmp_dir=$(mktemp -d)
trap 'rm -rf "$tmp_dir"' EXIT HUP INT TERM

curl -fsSL "$release_base/checksums.txt" -o "$tmp_dir/checksums.txt"
curl -fsSL "$release_base/$asset" -o "$tmp_dir/$asset"
expected=$(awk -v asset="$asset" '$2 == asset { print $1; count++ } END { if (count != 1) exit 1 }' "$tmp_dir/checksums.txt") || {
  echo "Missing or duplicate SHA-256 checksum for $asset" >&2
  exit 1
}
case "$expected" in
  *[!0-9a-fA-F]*|'') echo 'Invalid SHA-256 checksum' >&2; exit 1 ;;
esac
[ "${#expected}" -eq 64 ] || { echo 'Invalid SHA-256 checksum' >&2; exit 1; }

if command -v shasum >/dev/null 2>&1; then
  actual=$(shasum -a 256 "$tmp_dir/$asset" | awk '{ print $1 }')
elif command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$tmp_dir/$asset" | awk '{ print $1 }')
else
  echo 'shasum or sha256sum is required' >&2
  exit 1
fi
[ "$actual" = "$expected" ] || { echo "SHA-256 mismatch for $asset" >&2; exit 1; }

tar -xzf "$tmp_dir/$asset" -C "$tmp_dir" sa2
[ -f "$tmp_dir/sa2" ] || { echo 'Archive does not contain sa2' >&2; exit 1; }
chmod 755 "$tmp_dir/sa2"
[ "$("$tmp_dir/sa2" --version)" = "$version" ] || { echo 'Binary version mismatch' >&2; exit 1; }

mkdir -p "$install_dir"
if [ -e "$install_dir/sa2-cli" ] || [ -L "$install_dir/sa2-cli" ]; then
  [ -L "$install_dir/sa2-cli" ] && [ "$(readlink "$install_dir/sa2-cli")" = sa2 ] || {
    echo "$install_dir/sa2-cli already exists and is not the SA2 alias" >&2
    exit 1
  }
fi
cp "$tmp_dir/sa2" "$install_dir/.sa2-install-$$"
mv -f "$install_dir/.sa2-install-$$" "$install_dir/sa2"
if [ ! -L "$install_dir/sa2-cli" ]; then ln -s sa2 "$install_dir/sa2-cli"; fi
printf 'Installed %s to %s/sa2 (also available as sa2-cli)\n' "$version" "$install_dir"
case ":$PATH:" in
  *":$install_dir:"*) ;;
  *) printf 'Add %s to PATH to run sa2 or sa2-cli directly.\n' "$install_dir" ;;
esac
