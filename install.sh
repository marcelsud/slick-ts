#!/bin/sh
set -eu

repo="marcelsud/slick-ts"
version=${SLICK_VERSION:-latest}

die() {
  printf 'slick install: %s\n' "$1" >&2
  exit 1
}

[ "$(uname -s)" = "Linux" ] || die "only Linux is supported"

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) die "unsupported architecture: $(uname -m)" ;;
esac

case "$version" in
  latest|v[0-9]*) ;;
  *) die "SLICK_VERSION must be latest or a tag such as v0.1.0" ;;
esac
case "$version" in
  *[!A-Za-z0-9._-]*) die "SLICK_VERSION contains unsupported characters" ;;
esac

if [ -n "${SLICK_INSTALL_DIR:-}" ]; then
  install_dir=$SLICK_INSTALL_DIR
elif [ -n "${HOME:-}" ]; then
  install_dir=$HOME/.local/bin
else
  die "HOME is not set; set SLICK_INSTALL_DIR"
fi

for tool in awk curl mktemp sha256sum tar; do
  command -v "$tool" >/dev/null 2>&1 || die "$tool is required"
done

asset="slick-linux-$arch.tar.gz"
if [ "$version" = latest ]; then
  release_url="https://github.com/$repo/releases/latest/download"
else
  release_url="https://github.com/$repo/releases/download/$version"
fi

tmp_dir=$(mktemp -d)
stage=
cleanup() {
  rm -rf "$tmp_dir"
  [ -z "$stage" ] || rm -f "$stage"
}
trap cleanup 0
trap 'exit 1' 1 2 15

curl -fsSL "$release_url/$asset" -o "$tmp_dir/$asset"
curl -fsSL "$release_url/checksums.txt" -o "$tmp_dir/checksums.txt"
expected=$(awk -v asset="$asset" '$2 == asset { print $1; exit }' "$tmp_dir/checksums.txt")
[ -n "$expected" ] || die "checksum for $asset was not found"
printf '%s  %s\n' "$expected" "$asset" | (cd "$tmp_dir" && sha256sum -c -)

tar -xzf "$tmp_dir/$asset" -C "$tmp_dir"
[ -f "$tmp_dir/slick" ] || die "$asset does not contain slick"

mkdir -p "$install_dir"
target=$install_dir/slick
[ ! -d "$target" ] || die "$target is a directory"
stage=$install_dir/.slick.$$
cp "$tmp_dir/slick" "$stage"
chmod 0755 "$stage"
mv -f "$stage" "$target"
stage=

printf 'Installed slick to %s\n' "$target"
case ":${PATH:-}:" in
  *":$install_dir:"*) ;;
  *) printf 'Add %s to PATH to run slick.\n' "$install_dir" ;;
esac
printf 'Slick requires Node.js 20+ and TypeScript 5.9.3 in each checked project.\n'
