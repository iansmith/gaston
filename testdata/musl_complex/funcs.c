/* Every function of musl's src/complex, called over a table of arguments with
   zeros, infinities and NaNs in each part. The library is compiled by the
   compiler under test; the expected output is that of gcc with the musl it
   compiled, so a difference is a difference in the code of the library.

   One line per function and real part: a checksum of the results for every
   imaginary part. -DDETAIL prints the results themselves. A NaN counts as
   one value whatever its sign and payload, which the library does not
   specify. The long double functions are compared where long double is
   double, as it is for gaston's musl: they must return what the double ones
   return.

   -DLFORMS is for a library whose long double functions are not the double
   ones under another name, as picolibc's are not: it adds a line with the
   checksum of their results, as doubles, to each row (testdata/complex). */
#include <complex.h>
#include <float.h>
#include <math.h>
#include <stdio.h>
#include <string.h>

#define N 12
static const double dv[N] = { 0.0, -0.0, 0.5, -1.25, 3.0, -7.5, 1e-300, 1e300, 710.0, INFINITY, -INFINITY, NAN };
static const float fv[N] = { 0.0f, -0.0f, 0.5f, -1.25f, 3.0f, -7.5f, 1e-30f, 1e30f, 89.0f, INFINITY, -INFINITY, NAN };

static unsigned long long sum;
static unsigned long long lsum; /* of the long double results of the row */
static int lrow;                /* the row has some */
static int differ;

static unsigned long long dbits(double x)
{
	unsigned long long u;
	if (x != x)
		return 0x7ff8000000000000ULL;
	memcpy(&u, &x, 8);
	return u;
}

static unsigned fbits(float x)
{
	unsigned u;
	if (x != x)
		return 0x7fc00000;
	memcpy(&u, &x, 4);
	return u;
}

static void add(unsigned long long bits)
{
	int i;
	for (i = 0; i < 8; i++) {
		sum ^= bits >> 8 * i & 0xff;
		sum *= 0x100000001b3ULL;
	}
}

static void begin(void) { sum = lsum = 0xcbf29ce484222325ULL; lrow = 0; }

static void end(const char *name, int row)
{
#ifndef DETAIL
	printf("%s %d %016llx\n", name, row, sum);
#ifdef LFORMS
	if (lrow)
		printf("%sl %d %016llx\n", name, row, lsum);
#endif
#endif
}

static void dres(const char *name, int i, int j, double re, double im)
{
	add(dbits(re));
	add(dbits(im));
#ifdef DETAIL
	printf("%s(%a, %a) = %016llx %016llx\n", name, dv[i], dv[j], dbits(re), dbits(im));
#endif
}

static void fres(const char *name, int i, int j, float re, float im)
{
	add(fbits(re));
	add(fbits(im));
#ifdef DETAIL
	printf("%s(%a, %a) = %08x %08x\n", name, fv[i], fv[j], fbits(re), fbits(im));
#endif
}

/* The long double function against the double one. */
static void same(double re, double im, long double lre, long double lim)
{
#if LDBL_MANT_DIG == DBL_MANT_DIG
	if (dbits(re) != dbits((double)lre) || dbits(im) != dbits((double)lim))
		differ++;
#endif
#ifdef LFORMS
	unsigned long long row = sum;
	sum = lsum;
	add(dbits((double)lre));
	add(dbits((double)lim));
	lsum = sum;
	sum = row;
	lrow = 1;
#ifdef DETAIL
	printf(" long double: %016llx %016llx\n", dbits((double)lre), dbits((double)lim));
#endif
#endif
}

/* A function from complex to complex. */
#define CC(fn) do { \
	int i, j; \
	for (i = 0; i < N; i++) { \
		begin(); \
		for (j = 0; j < N; j++) { \
			double complex r = fn(CMPLX(dv[i], dv[j])); \
			long double complex lr = fn##l(CMPLXL(dv[i], dv[j])); \
			dres(#fn, i, j, creal(r), cimag(r)); \
			same(creal(r), cimag(r), creall(lr), cimagl(lr)); \
		} \
		end(#fn, i); \
		begin(); \
		for (j = 0; j < N; j++) { \
			float complex r = fn##f(CMPLXF(fv[i], fv[j])); \
			fres(#fn "f", i, j, crealf(r), cimagf(r)); \
		} \
		end(#fn "f", i); \
	} \
} while (0)

/* A function from complex to real; the parentheses take the function where
   the header has a macro too. */
#define CR(fn) do { \
	int i, j; \
	for (i = 0; i < N; i++) { \
		begin(); \
		for (j = 0; j < N; j++) { \
			double r = (fn)(CMPLX(dv[i], dv[j])); \
			long double lr = (fn##l)(CMPLXL(dv[i], dv[j])); \
			dres(#fn, i, j, r, 0); \
			same(r, 0, lr, 0); \
		} \
		end(#fn, i); \
		begin(); \
		for (j = 0; j < N; j++) { \
			float r = (fn##f)(CMPLXF(fv[i], fv[j])); \
			fres(#fn "f", i, j, r, 0); \
		} \
		end(#fn "f", i); \
	} \
} while (0)

/* cpow, with each of four exponents. */
static void powers(void)
{
	static const double complex w[4] = { CMPLX(2.0, 0.0), CMPLX(0.5, 1.0), CMPLX(-1.0, -0.0), CMPLX(0.0, 3.0) };
	static const float complex wf[4] = { CMPLXF(2.0f, 0.0f), CMPLXF(0.5f, 1.0f), CMPLXF(-1.0f, -0.0f), CMPLXF(0.0f, 3.0f) };
	int i, j, k;

	for (k = 0; k < 4; k++)
		for (i = 0; i < N; i++) {
			begin();
			for (j = 0; j < N; j++) {
				double complex r = cpow(CMPLX(dv[i], dv[j]), w[k]);
				long double complex lr = cpowl(CMPLXL(dv[i], dv[j]), w[k]);
				dres("cpow", i, j, creal(r), cimag(r));
				same(creal(r), cimag(r), creall(lr), cimagl(lr));
			}
			end("cpow", k * N + i);
			begin();
			for (j = 0; j < N; j++) {
				float complex r = cpowf(CMPLXF(fv[i], fv[j]), wf[k]);
				fres("cpowf", i, j, crealf(r), cimagf(r));
			}
			end("cpowf", k * N + i);
		}
}

int main(void)
{
	CC(cacos); CC(casin); CC(catan); CC(ccos); CC(csin); CC(ctan);
	CC(cacosh); CC(casinh); CC(catanh); CC(ccosh); CC(csinh); CC(ctanh);
	CC(cexp); CC(clog); CC(csqrt); CC(conj); CC(cproj);
	CR(cabs); CR(carg); CR(creal); CR(cimag);
	powers();
	printf("long double functions that differ from the double ones: %d\n", differ);
	return 0;
}
