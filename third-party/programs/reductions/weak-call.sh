# gaston: same-as-gcc; gcc: "20 11 20 21 21"
# gcc prints "20 11 20 21 21"; gaston printed "10 11 20 12 12" before the fix.
#
# A weak function that is called in the file that defines it: the call was
# bound to that definition by the compiler, with no relocation, so the strong
# definition of another file was called only through a pointer, and never by
# the file that has the default. The call goes through the symbol now, as the
# address always did.
#
# Found while testing -r, not in a program: musl's weak_alias is an alias, and
# a call of an alias was relocated already.
#
# Run in an empty directory: CC="gaston -musl" sh weak-call.sh
# (a script and not a C file: it takes two files).
set -e
cat >default.c <<'END'
#include <stdio.h>
__attribute__((weak)) int chosen(void) { return 10; }
__attribute__((weak)) int alone(void) { return 11; }
int late(void) { return 12; }
int before(void) { return late(); }
extern int late(void) __attribute__((weak));
int after(void) { return late(); }
int main(void) {
	int (*p)(void) = chosen;
	printf("%d %d %d %d %d\n", chosen(), alone(), p(), before(), after());
	return 0;
}
END
cat >strong.c <<'END'
int chosen(void) { return 20; }
int late(void) { return 21; }
END
$CC -o prog default.c strong.c
./prog
