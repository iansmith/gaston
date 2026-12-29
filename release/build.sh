#!/bin/sh
# Build the packages of a release: gaston for arm64 and x86-64 Linux hosts and
# for arm64 macOS hosts, with the musl sysroot and the default runtime. See
# release/README.md.
#
# Usage: release/build.sh vX.Y.Z [commit]
#   commit defaults to HEAD. What is not committed is not in the packages.
#
# Writes build/release/vX.Y.Z/. Nothing is tagged or pushed.
#
# Requires: go, git, curl, GNU tar. Any host: gaston is a cross compiler.
set -eu

die() { echo "build.sh: $*" >&2; exit 1; }

[ $# -ge 1 ] || die "usage: release/build.sh vX.Y.Z [commit]"
VERSION=$1
echo "$VERSION" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$' ||
	die "$VERSION is not of the form vX.Y.Z, which Go needs to put it in the binary"

ROOT=$(cd "$(dirname "$0")/.." && pwd)
COMMIT=$(git -C "$ROOT" rev-parse --verify "${2:-HEAD}^{commit}")
OUT=$ROOT/build/release/$VERSION
PICOLIBC=picolibc-1.8.6
PICOLIBC_SHA256=42696b358c249cfd6e13db672438d6549873ad26816823236e7c9447dbd01db0

mkdir -p "$ROOT/build/dl"
WS=$(mktemp -d "$ROOT/build/release-ws.XXXXXX")
trap 'rm -rf "$WS"' EXIT
trap 'exit 1' HUP INT TERM

# A clean clone, tagged only there: go build takes the version from the tag, and
# would add +dirty for a changed or untracked file.
SRC=$WS/src
git clone -q --shared --no-checkout "$ROOT" "$SRC"
git -C "$SRC" checkout -q --detach "$COMMIT"
git -C "$SRC" tag -d "$VERSION" >/dev/null 2>&1 || true
git -C "$SRC" -c tag.gpgSign=false tag "$VERSION" "$COMMIT"
EPOCH=$(git -C "$SRC" log -1 --format=%ct "$COMMIT")

# musl, by the pinned checksum of its fetch.sh; libc-test is not needed.
sum=$(sed -n 's/^MUSL_SHA256=//p' "$SRC/third-party/musl/fetch.sh")
musl=$(sed -n 's/^MUSL_VERSION=//p' "$SRC/third-party/musl/fetch.sh")
fetch() { # fetch FILE URL SHA256
	if [ ! -f "$1" ]; then
		curl -fsSL --connect-timeout 20 -o "$WS/download" "$2" ||
			curl -4 -fsSL --connect-timeout 20 -o "$WS/download" "$2" || die "cannot download $2"
		mv "$WS/download" "$1"
	fi
	echo "$3  $1" | sha256sum -c - >/dev/null || die "checksum mismatch: $1"
}
fetch "$ROOT/build/dl/musl-$musl.tar.gz" "https://musl.libc.org/releases/musl-$musl.tar.gz" "$sum"
fetch "$ROOT/build/$PICOLIBC.tar.gz" \
	"https://github.com/picolibc/picolibc/archive/refs/tags/${PICOLIBC#picolibc-}.tar.gz" "$PICOLIBC_SHA256"
mkdir "$SRC/build"
tar -xzf "$ROOT/build/dl/musl-$musl.tar.gz" -C "$SRC"
mv "$SRC/musl-$musl" "$SRC/musl"
tar -xzf "$ROOT/build/$PICOLIBC.tar.gz" -C "$WS"

# What gaston compiles for is the same for every host, so one copy serves all.
cd "$SRC"
go build -o build/gaston .
go run ./cmd/muslbuild -install "$WS/musl-sysroot" # fails if a file does not compile

COMMON=$WS/common
mkdir -p "$COMMON/lib/gaston/libc" "$COMMON/licenses"
cp -r "$WS/musl-sysroot" "$COMMON/lib/gaston/musl-sysroot"
cp libc/*.h "$COMMON/lib/gaston/libc/"
cp third-party/picolibc/output/lib/libgastonc.a "$COMMON/lib/gaston/"
cp musl/COPYRIGHT "$COMMON/licenses/musl-COPYRIGHT"
cp "$WS/$PICOLIBC/COPYING.picolibc" "$COMMON/licenses/picolibc-COPYING"
cp "$WS/$PICOLIBC/COPYING.NEWLIB" "$COMMON/licenses/newlib-COPYING"
cp "$(go env GOROOT)/LICENSE" "$COMMON/licenses/go-LICENSE"
for f in LICENSE LICENSE.md LICENSE.txt; do
	[ ! -f "$f" ] || cp "$f" "$COMMON/"
done
sed "s/@VERSION@/$VERSION/g" "$ROOT/release/PACKAGE.md" > "$COMMON/README.md"

rm -rf "$OUT"
mkdir -p "$OUT"
for target in linux-arm64 linux-x86_64 macos-arm64; do
	case $target in
	linux-arm64) goos=linux goarch=arm64 ;;
	linux-x86_64) goos=linux goarch=amd64 ;;
	macos-arm64) goos=darwin goarch=arm64 ;; # Go's linker signs it, which macOS on arm64 needs
	esac
	name=gaston-$VERSION-$target
	cp -r "$COMMON" "$WS/$name"
	mkdir "$WS/$name/bin"
	CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch \
		go build -trimpath -ldflags='-s -w' -o "$WS/$name/bin/gaston" .
	got=$(go version -m "$WS/$name/bin/gaston" | awk '$1 == "mod" { print $3 }')
	[ "$got" = "$VERSION" ] || die "$name says it is version '$got'"
	chmod -R u=rwX,go=rX "$WS/$name"
	tar -C "$WS" --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$EPOCH" -cf - "$name" |
		gzip -9n > "$OUT/$name.tar.gz"
done
cd "$OUT"
sha256sum ./*.tar.gz | sed 's|\./||' > SHA256SUMS
echo "commit $COMMIT"
echo "packages in $OUT:"
cat SHA256SUMS
