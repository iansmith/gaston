// A volatile object of each scalar type gives its value where it is read,
// and takes the value assigned, as an object that is not volatile does.
#include <stdio.h>

volatile _Bool gb = 1;
volatile signed char gsc = -3;
volatile unsigned char guc = 250;
volatile short gs = -30000;
volatile unsigned short gus = 60000;
volatile int gi = -7;
volatile unsigned gu = 4000000000u;
volatile long gl = -5000000000L;
volatile unsigned long gul = 18000000000000000000UL;
volatile float gf = 1.5f;
volatile double gd = -2.25;
volatile long double gld = 3.0625L;
volatile __int128 g128 = -1;
volatile double _Complex gz = 1.0;
volatile enum { E0, E7 = 7 } ge = E7;
char text[] = "volatile";
char *volatile gp = text;
volatile struct { int a; short b : 5; unsigned c : 3; } gst = {5, -4, 6};
volatile int ga[3] = {10, 20, 30};

static int twice(volatile int v) { v; return v + v; }
static double half(volatile double v) { return v / 2; }
static volatile int *self(volatile int *p) { return p; }

int main(void) {
	volatile _Bool b = gb;
	volatile signed char sc = gsc;
	volatile unsigned char uc = guc;
	volatile short s = gs;
	volatile unsigned short us = gus;
	volatile int i = gi;
	volatile unsigned u = gu;
	volatile long l = gl;
	volatile unsigned long ul = gul;
	volatile float f = gf;
	volatile double d = gd;
	volatile long double ld = gld;
	volatile __int128 w = g128;
	volatile double _Complex z = gz;
	char *volatile p = gp;

	gb, gsc, guc, gs, gus, gi, gu, gl, gul, gf, gd, gld, g128, gz, ge, gp, gst.a, ga[1];
	b; sc; uc; s; us; i; u; l; ul; f; d; ld; w; z; p;
	printf("%d %d %d %d %d %d %u %ld %lu\n", gb, gsc, guc, gs, gus, gi, gu, gl, gul);
	printf("%d %d %d %d %d %d %u %ld %lu\n", b, sc, uc, s, us, i, u, l, ul);
	printf("%g %g %g %g %g %g\n", gf, gd, (double)gld, f, d, (double)ld);
	printf("%d %d %g %g %d %s %s\n", (int)(g128 >> 100), (int)w, __real__ gz, __real__ z + __imag__ z, ge, gp, p);
	printf("%d %d %d %d %d\n", gst.a, gst.b, gst.c, ga[0] + ga[2], *self(&gi));

	// Conversions and promotions from what is read.
	printf("%d %d %u %ld\n", gsc + guc, gs * 2, gus + 0u, gu + 0L);
	printf("%g %g %g\n", gf + gi, gd * guc, (double)(gld + gl));
	printf("%d %d %d\n", gsc < 0, guc > 200, gu > 0);
	printf("%d %g\n", twice(21), half(5));

	// Assignments, compound and simple, and increments.
	gsc -= 126; guc += 10; gs = gs - 10000; gus++; gi *= -3; gu += 500000000u; gl >>= 4; gul /= 7;
	gf *= 2; gd = -gd; gld += 0.5L; g128 += 2; gb = !gb; ge = E0; gp += 3; gst.b++; gst.c += 3; ga[1] <<= 2;
	printf("%d %d %d %d %d %u %ld %lu\n", gsc, guc, gs, gus, gi, gu, gl, gul);
	printf("%g %g %g %d %d %d %s %d %d %d\n", gf, gd, (double)gld, (int)g128, gb, ge, gp, gst.b, gst.c, ga[1]);
	printf("%d %d %d %d\n", gi++, gi, --gi, gi--);
	i = gi = 5; printf("%d %d\n", i, gi);
	i += i; i = i + i; printf("%d %d\n", i, i ? i : -i);
	for (i = 0; i < 3; i++) u += i;
	printf("%d %u\n", i, u);
	return 0;
}
