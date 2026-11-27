#!/bin/sh
# mcload installer for Linux and macOS.
#
#   curl -fsSL https://raw.githubusercontent.com/OnFireByte/mcload/main/install.sh | sh
#
# Environment:
#   MCLOAD_VERSION      release tag to install (default: latest)
#   MCLOAD_INSTALL_DIR  destination directory (default: /usr/local/bin when
#                       writable, otherwise ~/.local/bin)
set -eu

REPO="OnFireByte/mcload"
BIN="mcload"

die() { printf 'mcload: %s\n' "$*" >&2; exit 1; }
info() { printf '%s\n' "$*"; }

if command -v curl >/dev/null 2>&1; then
	fetch() { curl -fsSL "$1"; }
	download() { curl -fsSL -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
	fetch() { wget -qO- "$1"; }
	download() { wget -qO "$2" "$1"; }
else
	die "curl or wget is required"
fi

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
	linux | darwin) ;;
	*) die "unsupported OS '$os'; build from source with: go install github.com/OnFireByte/mcload@latest" ;;
esac

arch=$(uname -m)
case "$arch" in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) die "unsupported architecture '$arch'" ;;
esac

version="${MCLOAD_VERSION:-}"
if [ -z "$version" ]; then
	version=$(fetch "https://api.github.com/repos/$REPO/releases/latest" 2>/dev/null |
		sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1) ||
		version=""
	[ -n "$version" ] || die "no published release found for $REPO; see https://github.com/$REPO/releases"
fi
case "$version" in
	v*) ;;
	*) version="v$version" ;;
esac
ver=${version#v}

asset="${BIN}_${ver}_${os}_${arch}.tar.gz"
base="https://github.com/$REPO/releases/download/$version"

tmp=$(mktemp -d 2>/dev/null || mktemp -d -t mcload)
trap 'rm -rf "$tmp"' EXIT INT TERM

info "Downloading $asset ($version)…"
download "$base/$asset" "$tmp/$asset" || die "download failed: $base/$asset"

# Verify against the release checksums when a sha256 tool is available. Missing
# checksums are tolerated; a mismatch is fatal.
if fetch "$base/checksums.txt" >"$tmp/checksums.txt" 2>/dev/null; then
	# Entries look like "<sha256>  ./mcload_<ver>_<os>_<arch>.tar.gz".
	want=$(awk -v a="$asset" '{
		n = $2
		sub(/^\.\//, "", n)
		if (n == a) { print $1; exit }
	}' "$tmp/checksums.txt")
	if [ -n "$want" ]; then
		got=""
		if command -v sha256sum >/dev/null 2>&1; then
			got=$(sha256sum "$tmp/$asset" | awk '{ print $1 }')
		elif command -v shasum >/dev/null 2>&1; then
			got=$(shasum -a 256 "$tmp/$asset" | awk '{ print $1 }')
		fi
		if [ -n "$got" ] && [ "$got" != "$want" ]; then
			die "checksum mismatch for $asset"
		fi
	fi
fi

tar -xzf "$tmp/$asset" -C "$tmp"

# Newer archives contain a plain "mcload"; v0.1.0 archives stored the binary
# under its asset name, so fall back to the first matching executable file.
src="$tmp/$BIN"
if [ ! -f "$src" ]; then
	src=$(find "$tmp" -maxdepth 1 -type f -name "${BIN}*" \
		! -name '*.tar.gz' ! -name '*.zip' | head -n 1)
fi
[ -n "${src:-}" ] && [ -f "$src" ] || die "$asset does not contain $BIN"
chmod +x "$src"

dir="${MCLOAD_INSTALL_DIR:-}"
if [ -z "$dir" ]; then
	if [ -w /usr/local/bin ]; then
		dir=/usr/local/bin
	else
		dir="$HOME/.local/bin"
	fi
fi
mkdir -p "$dir"
cp "$src" "$dir/$BIN"
chmod +x "$dir/$BIN"

info "Installed $BIN $ver to $dir/$BIN"
case ":$PATH:" in
	*":$dir:"*) ;;
	*) info "Add it to PATH: export PATH=\"$dir:\$PATH\"" ;;
esac
info "Run: $BIN <url|slug|project-id>"
