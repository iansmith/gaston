#!/bin/sh
# What testdata/musl_complex/funcs.c prints when gcc, not gaston, compiled
# picolibc's complex functions: the reference for testdata/complex/funcs.want.
#
# Usage: third-party/picolibc/complex-reference.sh TREE ARCHIVE > funcs.want
#   TREE     the source tree of a "build-native.sh --keep TREE ARCHIVE" run
#   ARCHIVE  the libgastonc.a of that run
#
# The 72 files of libm/complex are compiled by gcc -O0 with the headers and
# definitions gastonlibc gives them, and linked before the archive, so they
# take the place of its members; everything else (the real functions, stdio,
# the test program itself) is gaston's, as it is in the program under test.
#
# gcc has one long double on AArch64, binary128, and gaston's is a double in
# 16 bytes. The long double files are therefore compiled as what they are to
# gaston: preprocessed by gaston, then with "long double" spelled "double" and
# the L taken off the floating constants. A double _Complex function reads
# and returns the low halves of the registers a long double _Complex one of
# gaston's uses, so the two link.
#
# Requires: gcc for linux/arm64 (-O0), python3, and a host that runs the result.

set -eu

[ $# -eq 2 ] || { echo "usage: $0 TREE ARCHIVE" >&2; exit 1; }
TREE="$(cd "$1" && pwd)"
ARCHIVE="$(cd "$(dirname "$2")" && pwd)/$(basename "$2")"
REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
GASTON="$TREE/bin/gaston"
[ -x "$GASTON" ] || { echo "$GASTON: not the tree of a --keep run" >&2; exit 1; }

WS="$(mktemp -d)"
mkdir "$WS/gcc" "$WS/bin"
trap 'rm -rf "$WS"' EXIT
trap 'exit 1' HUP INT TERM

GCCFLAGS="-O0 -frounding-math -fno-stack-protector -fno-builtin -w -c"
cd "$TREE"
for f in libm/complex/*.c; do
    b="$(basename "$f" .c)"
    case "$b" in
        *l)
            "$GASTON" -E -I libm/complex -I libm/common -I libm/include -I picolibc/libc/include \
                -D '__RCSID(s)=struct __hack' "$f" > "$WS/$b.pp"
            python3 -I -c '
import re, sys
s = sys.stdin.read()
s = re.sub(r"\blong\s+double\b", "double", s)
s = re.sub(r"(?<![\w.])((?:\d+\.\d*|\.\d+)(?:[eE][-+]?\d+)?|\d+[eE][-+]?\d+|0[xX][0-9a-fA-F.]+[pP][-+]?\d+)[lL]\b", r"\1", s)
s = s.replace("__builtin_huge_vall", "__builtin_huge_val").replace("__builtin_signbitl", "__builtin_signbit")
sys.stdout.write(s)' < "$WS/$b.pp" > "$WS/$b.i.c"
            gcc $GCCFLAGS -o "$WS/gcc/$b.o" "$WS/$b.i.c"
            ;;
        *)
            gcc $GCCFLAGS -nostdinc -isystem "$(gcc -print-file-name=include)" \
                -Ilibm/complex -Ilibm/common -Ilibm/include -Ipicolibc/libc/include \
                -D'__RCSID(s)=struct __hack' -o "$WS/gcc/$b.o" "$f"
            ;;
    esac
done
# No binary128 arithmetic may be left in gcc's objects.
if nm "$WS"/gcc/*.o | grep -Eq ' U __[a-z]+tf[a-z0-9]*$'; then
    echo "a long double file still has binary128 arithmetic" >&2
    exit 1
fi

cd "$REPO_ROOT"
"$GASTON" -c -DLFORMS -o "$WS/main.o" testdata/musl_complex/funcs.c >&2
# gcc's objects call libgcc for the complex products and quotients.
"$GASTON" -o "$WS/bin/funcs" "$WS/main.o" "$WS"/gcc/*.o "$ARCHIVE" "$(gcc -print-libgcc-file-name)" >&2
"$WS/bin/funcs"
