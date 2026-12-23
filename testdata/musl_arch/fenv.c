/* Built by gaston in musl mode and, with -DHOSTED, by gcc against the host's
 * libc; both must print the same. */
#ifdef HOSTED
#include <stdio.h>
#include <stdlib.h>
#include <fenv.h>
static void put(const char *s) { fputs(s, stdout); }
static void put_long(long v) { printf("%ld", v); }
#define setround fesetround
#else
#include "util.h"
typedef struct { unsigned __fpcr, __fpsr; } fenv_t;
#define FE_DFL_ENV ((const fenv_t *)-1)
int fegetround(void);
int __fesetround(int);
int fetestexcept(int);
int feclearexcept(int);
int feraiseexcept(int);
int fegetenv(fenv_t *);
int fesetenv(const fenv_t *);
#define setround __fesetround
#endif

static void show(const char *what, long v)
{
	put(what);
	put(" ");
	put_long(v);
	put("\n");
}

static volatile double zero = 0, one = 1, three = 3, huge = 1e308, tiny = 1e-308;
static volatile double sink;

static long bits(double d)
{
	union { double d; long l; } u;
	u.d = d;
	return u.l;
}

static void flags(const char *what)
{
	int i;
	put(what);
	for (i = 1; i <= 16; i = i * 2) {
		put(" ");
		put_long(fetestexcept(i) != 0);
	}
	show("", fetestexcept(31));
	show("  clear", feclearexcept(31));
	show("  cleared", fetestexcept(31));
}

static int run(void)
{
	static int modes[4];
	fenv_t env, back;
	int i;
	modes[0] = 0x400000; modes[1] = 0x800000; modes[2] = 0xc00000; modes[3] = 0;

	feclearexcept(31);
	show("initial round", fegetround());
	sink = one / zero;  flags("divbyzero");
	sink = zero / zero; flags("invalid");
	sink = huge * huge; flags("overflow");
	sink = tiny * tiny; flags("underflow");
	sink = one / three; flags("inexact");
	sink = one + three; flags("exact");

	for (i = 1; i <= 16; i = i * 2) {
		show("raise", feraiseexcept(i));
		/* raising overflow or underflow may raise inexact, and glibc does */
		show("  now", fetestexcept(i == 16 ? 31 : 15));
	}
	show("clear two", feclearexcept(5));
	show("  left", fetestexcept(31));
	show("raise ignores other bits", feraiseexcept(0x100));
	show("  left", fetestexcept(-1));
	feclearexcept(31);

	for (i = 0; i < 4; i++) {
		show("set round", setround(modes[i]));
		show("  get", fegetround());
		show("  1/3", bits(one / three));
		show("  -1/3", bits(-one / three));
	}

	setround(0x800000);
	feclearexcept(31);
	feraiseexcept(3);
	show("getenv", fegetenv(&env));
	setround(0);
	feclearexcept(31);
	feraiseexcept(16);
	show("setenv", fesetenv(&env));
	show("  round", fegetround());
	show("  flags", fetestexcept(31));
	show("  1/3", bits(one / three));
	show("default env", fesetenv(FE_DFL_ENV));
	show("  round", fegetround());
	show("  flags", fetestexcept(31));
	fegetenv(&back);
	show("  same as zero", back.__fpcr + back.__fpsr);
	return 0;
}

#ifdef HOSTED
int main(void) { return run(); }
#else
void _start_c(long *sp)
{
	run();
	finish();
}
#endif
