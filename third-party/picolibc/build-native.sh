#!/bin/sh
# Rebuild libgastonc.a natively, with the gaston in this checkout.
#
# Same recipe as the Dockerfile next to this script, minus the container:
# picolibc 1.8.6 is downloaded, arranged in the flat layout gastonlibc
# expects, patched with gaston-picolibc.patch, and compiled by a gaston
# binary built from the current working tree.
#
# Usage: third-party/picolibc/build-native.sh [--install] [--keep DIR] [output.a]
#   output.a    defaults to build/libgastonc.a
#   --keep DIR  leaves the source tree, whose headers match the archive, in DIR
#   --install   also copies the archive and headers over the tracked
#               third-party/picolibc/output/{lib,include}
#
# Each run works in a directory of its own and puts the archive in place when it
# is complete, so several can run at once.
#
# Requires: go, curl, tar, patch. Any host OS: gaston is a cross compiler.

set -eu

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
PICOLIBC_VERSION=1.8.6
PICOLIBC_SHA256=42696b358c249cfd6e13db672438d6549873ad26816823236e7c9447dbd01db0

INSTALL=0
OUT="$REPO_ROOT/build/libgastonc.a"
KEEP=""
absolute() {
    case "$1" in
        /*) echo "$1" ;;
        *) echo "$(pwd)/$1" ;;
    esac
}
while [ $# -gt 0 ]; do
    case "$1" in
        --install) INSTALL=1 ;;
        --keep)
            [ $# -gt 1 ] || { echo "--keep needs a directory" >&2; exit 1; }
            shift
            KEEP="$(absolute "$1")"
            [ ! -e "$KEEP" ] || { echo "$KEEP exists" >&2; exit 1; } ;;
        -*) echo "unknown option $1" >&2; exit 1 ;;
        *) OUT="$(absolute "$1")" ;;
    esac
    shift
done

CACHE="$REPO_ROOT/build/picolibc-$PICOLIBC_VERSION.tar.gz"
mkdir -p "$REPO_ROOT/build" "$(dirname "$OUT")"
WS="$(mktemp -d "$REPO_ROOT/build/picolibc-ws.XXXXXX")"
trap 'rm -rf "$WS"' EXIT
trap 'exit 1' HUP INT TERM
# A module boundary, so "go build ./..." in the repo never walks this tree.
printf 'module picolibc-ws\n' > "$WS/go.mod"

if [ ! -f "$CACHE" ]; then
    echo "Downloading picolibc $PICOLIBC_VERSION ..."
    curl -sSfL -o "$WS/picolibc.tar.gz" \
        "https://github.com/picolibc/picolibc/archive/refs/tags/$PICOLIBC_VERSION.tar.gz"
    mv "$WS/picolibc.tar.gz" "$CACHE"
fi
if command -v sha256sum >/dev/null 2>&1; then
    got="$(sha256sum "$CACHE" | cut -d' ' -f1)"
else
    got="$(shasum -a 256 "$CACHE" | cut -d' ' -f1)"
fi
if [ "$got" != "$PICOLIBC_SHA256" ]; then
    echo "picolibc tarball checksum mismatch: got $got" >&2
    exit 1
fi

mkdir -p "$WS/src" "$WS/picolibc/libc" "$WS/libm" "$WS/bin"
tar xzf "$CACHE" -C "$WS/src"
SRC="$WS/src/picolibc-$PICOLIBC_VERSION"
for dir in tinystdio string ctype search misc argz stdlib locale posix signal time include; do
    cp -r "$SRC/newlib/libc/$dir" "$WS/picolibc/libc/"
done
cp -r "$SRC/newlib/libm/math" "$SRC/newlib/libm/common" "$SRC/newlib/libm/complex" "$WS/libm/"
mkdir "$WS/libm/ld"
cp "$SRC"/newlib/libm/ld/math_*.h "$SRC"/newlib/libm/ld/math_errl_*.c "$WS/libm/ld/"
rm -rf "$WS/src"

# Patch paths have prefix picolibc-pristine/cmd/gaston/ — strip 3 levels.
(cd "$WS" && patch -s -p3 < "$SCRIPT_DIR/gaston-picolibc.patch")

# gaston's own libc sources always come from the repo, and its <fenv.h> is the
# one that both of picolibc's include directories offer.
cp "$REPO_ROOT/libc/fenv.h" "$WS/picolibc/libc/include/fenv.h"
cp "$REPO_ROOT/libc/fenv.h" "$WS/libm/include/fenv.h"
cp -r "$REPO_ROOT/libc" "$WS/libc"

echo "Building gaston and gastonlibc from $REPO_ROOT ..."
(cd "$REPO_ROOT" && go build -o "$WS/bin/gaston" . && go build -o "$WS/bin/gastonlibc" ./cmd/gastonlibc)

# gastonlibc runs: <go> tool gaston -c ...; route that to the binary just built.
cat > "$WS/bin/go-gastonlibc" <<WRAP
#!/bin/sh
if [ "\$1" = "tool" ] && [ "\$2" = "gaston" ]; then
    shift 2
    exec "$WS/bin/gaston" "\$@"
fi
exec go "\$@"
WRAP
chmod +x "$WS/bin/go-gastonlibc"

echo "Compiling picolibc with gaston ..."
# gastonlibc writes objects to fixed names under the temp directory; keep them
# inside this workspace so concurrent rebuilds cannot collide.
mkdir -p "$WS/tmp"
(cd "$WS" && TMPDIR="$WS/tmp" "$WS/bin/gastonlibc" -go "$WS/bin/go-gastonlibc" -o "$WS/libgastonc.a")
cp "$WS/libgastonc.a" "$OUT.$$" # OUT may be on another file system
mv "$OUT.$$" "$OUT"
echo "Archive: $OUT"

if [ "$INSTALL" = 1 ]; then
    DEST="$SCRIPT_DIR/output"
    mkdir -p "$DEST/lib" "$DEST/include"
    cp "$OUT" "$DEST/lib/libgastonc.a"
    rm -rf "$DEST/include"
    mkdir -p "$DEST/include"
    cp -r "$WS/picolibc/libc/include/." "$DEST/include/"
    cp -r "$WS/libm/include/." "$DEST/include/"
    echo "Installed into $DEST"
fi

# The headers that the archive was compiled with, for the test that compares
# gaston's default headers with them (headers_archive_test.go).
TREE="$REPO_ROOT/build/picolibc-tree"
rm -rf "$TREE"
for dir in libm/include picolibc/libc/include picolibc/libc/tinystdio; do
    mkdir -p "$TREE/$dir"
    cp -r "$WS/$dir/." "$TREE/$dir/"
done

if [ -n "$KEEP" ]; then
    mkdir -p "$(dirname "$KEEP")"
    mv "$WS" "$KEEP"
fi
