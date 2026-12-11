#!/bin/sh
# Prints the path of a cmdok binary: $CMDOK_BIN, cmdok on PATH, or the release
# matching .claude-plugin/plugin.json, downloaded once and checksum-verified.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)

bin=${CMDOK_BIN:-$(command -v cmdok || true)}
if [ -z "$bin" ]; then
  version=$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' "$root/.claude-plugin/plugin.json")
  data=${CLAUDE_PLUGIN_DATA:-${XDG_DATA_HOME:-$HOME/.local/share}/cmdok}
  bin="$data/bin/$version/cmdok"
  if [ ! -x "$bin" ]; then
    os=$(uname -s | tr '[:upper:]' '[:lower:]')
    case $(uname -m) in
      x86_64 | amd64) arch=amd64 ;;
      arm64 | aarch64) arch=arm64 ;;
      *) echo "cmdok: unsupported architecture $(uname -m)" >&2; exit 1 ;;
    esac
    archive="cmdok_${os}_${arch}.tar.gz"
    base="https://github.com/mkusaka/cmdok/releases/download/v$version"
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    curl -fsSL -o "$tmp/$archive" "$base/$archive"
    curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt"
    want=$(awk -v f="$archive" '$2 == f { print $1 }' "$tmp/checksums.txt")
    if command -v sha256sum >/dev/null; then
      got=$(sha256sum "$tmp/$archive" | awk '{ print $1 }')
    else
      got=$(shasum -a 256 "$tmp/$archive" | awk '{ print $1 }')
    fi
    if [ -z "$want" ] || [ "$want" != "$got" ]; then
      echo "cmdok: checksum mismatch for $archive" >&2
      exit 1
    fi
    tar -xzf "$tmp/$archive" -C "$tmp" cmdok
    mkdir -p "$(dirname "$bin")"
    mv "$tmp/cmdok" "$bin.tmp.$$"
    mv "$bin.tmp.$$" "$bin"
  fi
fi

printf '%s\n' "$bin"
