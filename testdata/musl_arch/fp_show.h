/* Prints values together with the exception flags that computing them raised.
 * Used by programs built by gaston in musl mode and, with -DHOSTED, by gcc
 * -frounding-math against the host's libc; both must print the same. */
#ifdef HOSTED
#include <stdio.h>
#include <fenv.h>
static void put(const char *s) { fputs(s, stdout); }
static void put_long(long v) { printf("%ld", v); }
#else
#include "util.h"
int fetestexcept(int);
int feclearexcept(int);
#endif

static void put_hex(unsigned long v)
{
	char s[17];
	int i;
	for (i = 0; i < 16; i++)
		s[i] = "0123456789abcdef"[v >> (60 - 4 * i) & 15];
	s[16] = 0;
	put(s);
}

static void line(const char *what, int flags)
{
	put(" ");
	put_long(flags);
	put(" ");
	put(what);
	put("\n");
}

static unsigned long bits(volatile double *p) { return *(volatile unsigned long *)p; }
static unsigned long bitsf(volatile float *p) { return *(volatile unsigned *)p; }

/* a double, a float or an integer expression */
#define D(e) do { volatile double r; int f; feclearexcept(31); r = (e); \
	f = fetestexcept(31); put_hex(bits(&r)); line(#e, f); } while (0)
#define F(e) do { volatile float r; int f; feclearexcept(31); r = (e); \
	f = fetestexcept(31); put_hex(bitsf(&r)); line(#e, f); } while (0)
#define I(e) do { volatile long r; int f; feclearexcept(31); r = (e); \
	f = fetestexcept(31); put_long(r); line(#e, f); } while (0)
