/* 128-bit and complex values, which take two words of the frame or a struct
   temporary each: many at once, across calls, loops and ?:. */
#include <stdio.h>
#include <complex.h>

typedef __int128 i128;
typedef unsigned __int128 u128;

static void show(const char *what, i128 v)
{
	printf("%s %016lx%016lx\n", what, (unsigned long)((u128)v >> 64), (unsigned long)v);
}
static i128 sq(i128 x) { return x * x + 1; }
static u128 rot(u128 x, int n) { return x << n | x >> (128 - n); }
static i128 pick(int k, i128 a, i128 b, i128 c) { return k == 0 ? a : k == 1 ? b : c; }

static i128 poly(i128 x, long a, long b)
{
	return ((x * a + b) * (x - a) + (x << 3)) * ((x >> 5) + b) - (sq(x + a) ^ sq(x - b)) + ((i128)a * b << 40)
	     + (x > a ? sq(x) - (x / (b | 1)) : -(x % (a | 1)) * (i128)b) + (i128)rot((u128)x, (int)(a & 63) + 1);
}

static i128 loop(int n, i128 seed)
{
	i128 r = seed;
	for (int i = 0; i < n; i++) {
		r = (r * 6364136223846793005ULL + 1442695040888963407ULL) ^ (r >> 61)
		  + ({ i128 s = 0; for (int k = 0; k <= i % 4; k++) s += sq(r + k) >> k; s; }) * (i + 1);
		r += pick(i % 3, r << 1, sq(r) - (i128)i, (i128)rot((u128)r, 17)) * (r & 1 ? 3 : -5);
	}
	return r;
}

static double complex bar(double complex a) { return creal(a) - cimag(a) * I; }
static double complex cmix(double complex a, double complex b) { return a * b + bar(a) / (b + 1.5) - 2 * a; }
static float complex fmix(float complex a, float complex b) { return (a + b) * (a - b) + a / (b + 2.0f); }

static void complexes(void)
{
	double complex z = 1.5 + 2.0 * I, w = -0.25 + 0.5 * I;
	for (int i = 0; i < 6; i++) {
		double complex t = cmix(z * w + i, cmix(w, z) - z / (w + 3)) * (i & 1 ? z : bar(w)) + (z + w) * (z - w) / (2 + I * i);
		z = (t + cmix(z, t)) / (4 + creal(t) * creal(t) + cimag(t) * cimag(t)) + (i > 2 ? w * w : -w) * 0.5;
		w = w * (0.5 - 0.25 * I) + cmix(w + z, w - z) * 0.01;
		printf("%d %.6f %.6f %.6f %.6f\n", i, creal(z), cimag(z), creal(w), cimag(w));
	}
	float complex f = 0.5f + 1.0f * I, g = 2.0f - 0.5f * I;
	for (int i = 0; i < 4; i++) {
		f = fmix(f * g, fmix(g, f) + i) * 0.125f + (f + g) / (g - f + 3.0f);
		g = g * 0.5f + fmix(f, g) * (i & 1 ? 0.25f : -0.25f);
	}
	printf("%.4f %.4f %.4f %.4f\n", (double)crealf(f), (double)cimagf(f), (double)crealf(g), (double)cimagf(g));
}

int main(void)
{
	show("poly", poly(12345, 678, -91011));
	show("poly", poly(-((i128)1 << 100) + 77, 0x7fffffffffffL, 3));
	show("poly", poly((i128)0x123456789abcdefLL << 50 | 0xfedcba, -5, 0x1234567));
	show("loop", loop(1, 1));
	show("loop", loop(40, -99));
	show("loop", loop(300, (i128)0xdeadbeefcafeLL << 64 | 12345));
	show("held", ({ i128 q = 5; sq(q + 2); }) * sq(9) - ({ long k = 3; sq(k) << 70; }) * (sq(1) + sq(2)));
	show("mixed", sq(loop(5, 3)) * (long)creal(cmix(2, 3)) + (i128)(long)cimag(cmix(2 + I, 3 - I) * 1000));
	complexes();
	return 0;
}
