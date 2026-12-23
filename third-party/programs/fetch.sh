#!/bin/sh
# Populate the gitignored third-party/programs/src/ with the pinned release
# tarballs of cmd/progtest. Idempotent: a directory already there is left
# alone. The verified tarballs are kept in build/dl/.
set -eu

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
SRC=$ROOT/third-party/programs/src
DL=$ROOT/build/dl

die() { echo "fetch.sh: $*" >&2; exit 1; }

mkdir -p "$DL" "$SRC"
TMP=$(mktemp -d "$DL/tmp.XXXXXX")
trap 'rm -rf "$TMP"' EXIT

# fetch <directory the tarball unpacks to> <file name> <sha256> <url>
fetch() {
	dir=$1 tarball=$DL/$2 sum=$3 url=$4
	if ! echo "$sum  $tarball" | sha256sum -c - >/dev/null 2>&1; then
		curl -fsSL --connect-timeout 20 -o "$TMP/dl" "$url" ||
			curl -4 -fsSL --connect-timeout 20 -o "$TMP/dl" "$url" ||
			die "cannot download $url"
		echo "$sum  $TMP/dl" | sha256sum -c - >/dev/null 2>&1 || die "checksum mismatch for $url"
		mv "$TMP/dl" "$tarball"
	fi
	if [ -e "$SRC/$dir" ]; then
		echo "$dir: already present, left alone"
		return
	fi
	mkdir "$TMP/$dir.x"
	tar -xzf "$tarball" -C "$TMP/$dir.x"
	mv "$TMP/$dir.x/$dir" "$SRC/$dir"
	echo "$dir: unpacked"
}

fetch lua-5.4.7 lua-5.4.7.tar.gz \
	9fbf5e28ef86c69858f6d3d34eccc32e911c1a28b4120ff3e84aaa70cfbf1e30 \
	https://www.lua.org/ftp/lua-5.4.7.tar.gz
fetch lua-5.4.7-tests lua-5.4.7-tests.tar.gz \
	8a4898ffe4c7613c8009327a0722db7a41ef861d526c77c5b46114e59ebf811e \
	https://www.lua.org/tests/lua-5.4.7-tests.tar.gz
fetch zlib-1.3.1 zlib-1.3.1.tar.gz \
	9a93b2b7dfdac77ceba5a558a580e74667dd6fede4585b91eefb60f03b72df23 \
	https://github.com/madler/zlib/releases/download/v1.3.1/zlib-1.3.1.tar.gz
fetch bzip2-1.0.8 bzip2-1.0.8.tar.gz \
	ab5a03176ee106d3f0fa90e381da478ddae405918153cca248e682cd0c4a2269 \
	https://sourceware.org/pub/bzip2/bzip2-1.0.8.tar.gz
fetch sqlite-autoconf-3460100 sqlite-autoconf-3460100.tar.gz \
	67d3fe6d268e6eaddcae3727fce58fcc8e9c53869bdd07a0c61e38ddf2965071 \
	https://sqlite.org/2024/sqlite-autoconf-3460100.tar.gz
fetch cJSON-1.7.18 cJSON-1.7.18.tar.gz \
	3aa806844a03442c00769b83e99970be70fbef03735ff898f4811dd03b9f5ee5 \
	https://github.com/DaveGamble/cJSON/archive/refs/tags/v1.7.18.tar.gz
fetch pigz-2.8 pigz-2.8.tar.gz \
	2f7f6a6986996d21cb8658535fff95f1c7107ddce22b5324f4b41890e2904706 \
	https://github.com/madler/pigz/archive/refs/tags/v2.8.tar.gz
fetch mujs-1.3.5 mujs-1.3.5.tar.gz \
	78a311ae4224400774cb09ef5baa2633c26971513f8b931d3224a0eb85b13e0b \
	https://mujs.com/downloads/mujs-1.3.5.tar.gz
fetch monocypher-4.0.2 monocypher-4.0.2.tar.gz \
	38d07179738c0c90677dba3ceb7a7b8496bcfea758ba1a53e803fed30ae0879c \
	https://monocypher.org/download/monocypher-4.0.2.tar.gz
