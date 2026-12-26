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

# The interface of its libc.so, which cmd/muslbuild compares with: name,
# binding, kind and the size of an object.
readelf -W --dyn-syms "$REF/sysroot/lib/libc.so" |
	awk '$1 ~ /^[0-9]+:$/ && $7 != "UND" && $5 != "LOCAL" {
		kind = $4 == "FUNC" ? "function" : $4 == "OBJECT" ? "object " $3 : "STT_" $4
		print $8, $5 == "WEAK" ? "weak" : "strong", kind
	}' | sort >"$REF/libc-so-symbols.txt"
echo "symbols:   $REF/libc-so-symbols.txt (tracked in third-party/musl/reference)"
