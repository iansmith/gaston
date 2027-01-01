#!/bin/sh
# Try a package of a release on the machine it is for: unpack it, compile and
# link a few programs with its gaston, and print one line with a digest for
# each file that it made. See release/README.md.
#
# Usage: release/try.sh gaston-vX.Y.Z-TARGET.tar.gz > digests.txt
#
# gaston makes the same bytes on every host, so the lines of the packages of
# one release are the same. On arm64 Linux the programs are run as well.
#
# On a Mac with Apple silicon the package then makes programs for the Mac,
# which is what it does there when a command names no target: a program, a
# library and a program that uses it, a plug-in and a program that loads it,
# and a program of C and assembly with threads. They are run. This needs the
# SDK of macOS, which Xcode or its command line tools install.
#
# TRY_EMULATOR=qemu-x86_64 runs the package's gaston in an emulator, for the
# x86-64 package on an arm64 host.
#
# Requires: sh, tar, and sha256sum or shasum.
set -eu

die() { echo "try.sh: $*" >&2; exit 1; }
say() { echo "try.sh: $*" >&2; }

[ $# -eq 1 ] || die "usage: release/try.sh gaston-vX.Y.Z-TARGET.tar.gz"
case $1 in /*) PKG=$1 ;; *) PKG=$PWD/$1 ;; esac
[ -f "$PKG" ] || die "no file $1"
NAME=$(basename "$PKG" .tar.gz)
VERSION=$(echo "$NAME" | sed -n 's/^gaston-\(v[0-9][^-]*\(-[0-9A-Za-z.]*\)\{0,1\}\)-[a-z]*-[a-z0-9_]*$/\1/p')
[ -n "$VERSION" ] || die "$NAME is not gaston-vX.Y.Z-TARGET"

WS=$(mktemp -d)
trap 'rm -rf "$WS"' EXIT
trap 'exit 1' HUP INT TERM
cd "$WS"
tar -xzf "$PKG"
[ -x "$NAME/bin/gaston" ] || die "the package has no $NAME/bin/gaston"
SYSROOT=$WS/$NAME/lib/gaston/musl-sysroot
gaston() { ${TRY_EMULATOR:-} "$WS/$NAME/bin/gaston" "$@"; }

unset GASTON_TARGET
got=$(gaston --version)
got=$(printf '%s\n' "$got" | head -1)
say "$(uname -s) $(uname -m): $got"
case $got in *"$VERSION"*) ;; *) die "--version does not say $VERSION: $got" ;; esac

mkdir work
cd work
cat > hello.c <<'END'
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

struct point { double x, y; };

static int by_x(const void *a, const void *b) {
    const struct point *p = a, *q = b;
    return (p->x > q->x) - (p->x < q->x);
}

int main(int argc, char **argv) {
    struct point ps[] = {{3, 4}, {1, 2}, {-5, 12}};
    qsort(ps, 3, sizeof ps[0], by_x);
    long double sum = 0;
    for (int i = 0; i < 3; i++)
        sum += sqrtl((long double)(ps[i].x * ps[i].x + ps[i].y * ps[i].y));
    char buf[64];
    snprintf(buf, sizeof buf, "%s %d %.3Lf %zu", argc > 1 ? argv[1] : "hello", (int)ps[0].x, sum, strlen("gaston"));
    puts(buf);
    return 0;
}
END
cat > plain.c <<'END'
#include <stdio.h>

int main(void) {
    printf("plain %d %s\n", 6 * 7, "ok");
    return 0;
}
END
cat > shape.c <<'END'
#include <stdio.h>

static int calls;
__thread int last;

int area(int w, int h) {
    calls++;
    return last = w * h;
}

void report(void) { printf("area was called %d times, last %d\n", calls, last); }
END
cat > user.c <<'END'
#include <stdio.h>

int area(int, int);
void report(void);
extern __thread int last;

int main(void) {
    int first = area(3, 4);
    int second = area(5, 6);
    printf("%d %d\n", first, second);
    report();
    return last == 30 ? 0 : 1;
}
END
cat > twice.S <<'END'
#define RESULT w0
	.text
	.globl	twice
	.type	twice, %function
twice:
	add	RESULT, w0, w0
	ret
	.size	twice, .-twice
END
cat > threads.c <<'END'
#include <pthread.h>
#include <stdio.h>

int twice(int);
static __thread int mine;
static int total;
static pthread_mutex_t lock = PTHREAD_MUTEX_INITIALIZER;

static void *work(void *arg) {
    mine = twice(*(int *)arg);
    pthread_mutex_lock(&lock);
    total += mine;
    pthread_mutex_unlock(&lock);
    return 0;
}

int main(void) {
    pthread_t t[4];
    int n[4] = {1, 2, 3, 4};
    for (int i = 0; i < 4; i++)
        pthread_create(&t[i], 0, work, &n[i]);
    for (int i = 0; i < 4; i++)
        pthread_join(t[i], 0);
    printf("total %d, mine %d\n", total, mine);
    return 0;
}
END

# Names without a directory: nothing of this machine is in what is made.
# These are Linux programs on every host: -musl asks for one, and so does the
# name of the target, which a Mac needs where there is no -musl.
gaston -musl -c hello.c -o hello.o
gaston -musl hello.o -o hello
gaston -musl -s hello.c -o hello-stripped
gaston -musl -static-pie -fPIE hello.c -o hello-static-pie
gaston --target=aarch64-linux-gnu plain.c -o plain
gaston -musl -fPIC -c shape.c -o shape.o
gaston -musl -shared shape.o -o libshape.so
gaston -musl -fPIE -pie user.c -L. -lshape -o user
gaston -musl -c twice.S -o twice.o
gaston -musl -pthread threads.c twice.o -o threads
PRODUCTS="hello.o hello hello-stripped hello-static-pie plain shape.o libshape.so user twice.o threads"

if command -v sha256sum >/dev/null 2>&1; then
	digest() { sha256sum "$1"; }
else
	digest() { shasum -a 256 "$1"; }
fi
for f in $PRODUCTS; do
	[ -s "$f" ] || die "$f was not made"
	sum=$(digest "$f")
	echo "$f ${sum%% *}"
done

expect() { # expect WANT COMMAND...
	want=$1; shift
	out=$("$@") || die "$* exits with $?"
	[ "$out" = "$want" ] || die "$* prints '$out', not '$want'"
}
if [ "$(uname -s)" = Linux ] && [ "$(uname -m)" = aarch64 ]; then
	expect "hello -5 20.236 6" ./hello
	expect "try -5 20.236 6" ./hello-stripped try
	expect "hello -5 20.236 6" ./hello-static-pie
	expect "plain 42 ok" ./plain
	expect "12 30
area was called 2 times, last 30" "$SYSROOT/lib/ld-musl-aarch64.so.1" --library-path . ./user
	expect "total 20, mine 0" ./threads
	say "the Linux programs run and print what they should"
else
	say "not arm64 Linux: the Linux programs are not run here"
fi

if [ "$NAME" = "gaston-$VERSION-macos-arm64" ]; then
	[ "$(uname -sm)" = "Darwin arm64" ] || die "the Mac trial requires Apple silicon"
	# The default target must produce native Mac programs.
	mkdir mac
	cd mac
	cat > twice.S <<'END'
#define RESULT w0
	.text
	.globl	_twice
	.p2align	2
_twice:
	add	RESULT, w0, w0
	ret
END
	cat > plugin.c <<'END'
int area(int, int);

int answer(void) { return area(6, 7); }
END
	cat > loads.c <<'END'
#include <dlfcn.h>
#include <stdio.h>

int area(int w, int h) { return w * h; }

int main(void) {
    void *plugin = dlopen("./plugin.bundle", RTLD_NOW);
    if (!plugin) {
        printf("%s\n", dlerror());
        return 1;
    }
    int (*answer)(void) = (int (*)(void))dlsym(plugin, "answer");
    printf("the plug-in says %d\n", answer ? answer() : -1);
    return dlclose(plugin);
}
END
	got=$(gaston -dumpmachine)
	case $got in arm64-apple-darwin*) ;; *) die "on a Mac the target is $got, not the Mac" ;; esac
	gaston ../hello.c -o hello
	gaston -c ../shape.c -o shape.o
	gaston -dynamiclib shape.o -install_name @rpath/libshape.dylib -o libshape.dylib
	gaston ../user.c -L. -lshape -Wl,-rpath,@loader_path -o user
	gaston -bundle -undefined dynamic_lookup plugin.c -o plugin.bundle
	gaston loads.c -o loads
	gaston -c twice.S -o twice.o
	gaston -pthread ../threads.c twice.o -o threads
	expect "hello -5 20.236 6" ./hello
	expect "12 30
area was called 2 times, last 30" ./user
	expect "the plug-in says 42" ./loads
	expect "total 20, mine 0" ./threads
	say "the programs for the Mac run and print what they should"
fi
say "$NAME: ok"
