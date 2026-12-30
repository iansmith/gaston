#!/bin/sh
# Populate the gitignored ./musl and ./libc-test with pinned upstream sources.
# Idempotent. An existing ./musl is never touched; an existing ./libc-test is
# only checked against the pin. The verified musl tarball is kept in build/dl/,
# where reference.sh takes its pristine source from.
set -eu

MUSL_VERSION=1.2.5
MUSL_URL=https://musl.libc.org/releases/musl-$MUSL_VERSION.tar.gz
# The checksum below holds for it too.
MUSL_MIRROR=https://sources.buildroot.net/musl/musl-$MUSL_VERSION.tar.gz
MUSL_SHA256=a9a118bbe84d8764da0ea0d28b3ab3fae8477fc7e4085d90102b8596fc7c75e4
LIBCTEST_URL=https://repo.or.cz/libc-test.git
# Its author's own server, for when that one does not answer. The commit is
# in both, and it is what is checked out.
LIBCTEST_SOURCE=git://nsz.repo.hu:49100/repo/libc-test
LIBCTEST_COMMIT=63e36e934e8f2bedf645303a90b64098e2af6c8f

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
TARBALL=$ROOT/build/dl/musl-$MUSL_VERSION.tar.gz

die() { echo "fetch.sh: $*" >&2; exit 1; }
sum_ok() { [ -f "$1" ] && echo "$MUSL_SHA256  $1" | sha256sum -c - >/dev/null 2>&1; }

mkdir -p "$ROOT/build/dl"
TMP=$(mktemp -d "$ROOT/build/dl/tmp.XXXXXX")
trap 'rm -rf "$TMP"' EXIT

if ! sum_ok "$TARBALL"; then
	# musl.libc.org publishes IPv6 addresses that are unreachable from some
	# hosts, hence the IPv4 retry.
	curl -fsSL --connect-timeout 20 -o "$TMP/musl.tar.gz" "$MUSL_URL" ||
		curl -4 -fsSL --connect-timeout 20 -o "$TMP/musl.tar.gz" "$MUSL_URL" ||
		curl -fsSL --connect-timeout 20 -o "$TMP/musl.tar.gz" "$MUSL_MIRROR" ||
		die "cannot download $MUSL_URL"
	sum_ok "$TMP/musl.tar.gz" || die "checksum mismatch for $MUSL_URL"
	mv "$TMP/musl.tar.gz" "$TARBALL"
fi

if [ -e "$ROOT/musl" ]; then
	echo "musl: already present, left alone"
else
	mkdir "$TMP/x"
	tar -xzf "$TARBALL" -C "$TMP/x"
	mv "$TMP/x/musl-$MUSL_VERSION" "$ROOT/musl"
	echo "musl: unpacked $MUSL_VERSION"
fi

if [ -e "$ROOT/libc-test" ]; then
	head=$(git -C "$ROOT/libc-test" rev-parse HEAD 2>/dev/null) || die "./libc-test is not a git checkout"
	[ -e "$ROOT/libc-test/.git" ] || die "./libc-test is not a git checkout"
	[ "$head" = "$LIBCTEST_COMMIT" ] || die "./libc-test is at $head, want $LIBCTEST_COMMIT"
	echo "libc-test: already present at the pinned commit"
else
	git clone -q "$LIBCTEST_URL" "$TMP/libc-test" || {
		rm -rf "$TMP/libc-test"
		git clone -q "$LIBCTEST_SOURCE" "$TMP/libc-test"
	} || die "cannot clone $LIBCTEST_URL or $LIBCTEST_SOURCE"
	git -C "$TMP/libc-test" checkout -q --detach "$LIBCTEST_COMMIT"
	mv "$TMP/libc-test" "$ROOT/libc-test"
	echo "libc-test: cloned at $LIBCTEST_COMMIT"
fi
