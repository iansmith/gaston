# gaston: same-as-gcc; gcc: "ok"
# gcc prints "ok"; gaston said "-r: not supported: the linker makes
# executables only" before it had the relocatable link (relink.go).
#
# Kbuild links the objects of a directory into one, built-in.o, with
# "$(LD) -r", and BusyBox's Makefile has LD = $(CC) -nostdlib. With gaston the
# build of BusyBox 1.36.1 stopped at its first such link, applets/built-in.o.
#
# Run in an empty directory: CC="gaston -musl" sh relocatable-link.sh
# (a script and not a C file: it is about a link that makes no program, which
# TestReductions does not run).
set -e
cat >one.c <<'END'
int one(void) { return 1; }
END
cat >two.c <<'END'
int one(void);
int two(void) { return one() + 1; }
END
cat >main.c <<'END'
#include <stdio.h>
int two(void);
int main(void) { puts(two() == 2 ? "ok" : "wrong"); return 0; }
END
$CC -c one.c two.c main.c
$CC -nostdlib -r -o built-in.o one.o two.o
$CC -o prog main.o built-in.o
./prog
