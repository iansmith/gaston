#!/usr/bin/env bash
# Build pristine musl 1.2.5 with gcc, shared library and loader included, into
# build/musl-shared-ref/sysroot: the reference of everything dynamic. Its
# loader is named by its place there (--syslibdir), so programs that its
# musl-gcc links run without anything installed in /lib.
set -euo pipefail
export LC_ALL=C
unset CC CFLAGS CPPFLAGS LDFLAGS LDLIBS CROSS_COMPILE REALGCC MAKEFLAGS MFLAGS
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
REF=$ROOT/build/musl-shared-ref
JOBS=${JOBS:-4}
[ -f "$ROOT/build/dl/musl-1.2.5.tar.gz" ] || "$ROOT/third-party/musl/fetch.sh"
rm -rf "$REF"
mkdir -p "$REF/src" "$REF/build"
tar -xzf "$ROOT/build/dl/musl-1.2.5.tar.gz" -C "$REF/src" --strip-components=1
cd "$REF/build"
"$REF/src/configure" --prefix="$REF/sysroot" --syslibdir="$REF/sysroot/lib" --enable-wrapper=gcc CC=gcc >"$REF/log" 2>&1
make -j"$JOBS" >>"$REF/log" 2>&1
make install >>"$REF/log" 2>&1
echo "reference: $REF/sysroot"
