/* The long double functions of musl: for each, a checksum of the results' bits
   and of the exceptions over many operands, and over the rounding modes. The
   functions are called through pointers, so that no compiler computes one.
   library.want is what gcc prints with a musl built by gcc. */
#include <complex.h>
#include <fenv.h>
#include <float.h>
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <wchar.h>

typedef long double Q;
typedef _Complex long double C;
typedef union { Q q; uint64_t w[2]; } V;

static uint64_t sum;
static void add(uint64_t v) { sum = (sum ^ v) * 0x100000001b3; sum ^= sum >> 29; }
static void addq(Q q)
{
	V v = { q };
	add(v.w[0]);
	add(v.w[1]);
}
/* The sign of a NaN from an expression in the library's C code depends on the
   order that the compiler gives the operands: a part counts as NaN or by bits. */
static void addc(C z)
{
	if (isnan(creall(z))) add(1); else addq(creall(z));
	if (isnan(cimagl(z))) add(1); else addq(cimagl(z));
}
static void start(int mode) { fesetround(mode); feclearexcept(FE_ALL_EXCEPT); }
static void stop(void) { add(fetestexcept(FE_ALL_EXCEPT)); }

static Q x[400];
static int nx;
static uint64_t state = 1;
static uint64_t rnd(void)
{
	state ^= state << 13;
	state ^= state >> 7;
	state ^= state << 17;
	return state;
}
static const int modes[] = { FE_TONEAREST, FE_UPWARD, FE_DOWNWARD, FE_TOWARDZERO };

static void operands(void)
{
	static const Q some[] = {
		0, 1, 2, 3, 0.5L, 0.1L, 10, 1e10L, 1e-10L, 1e300L, 1e-300L, 1e4000L, 1e-4000L, 1e4932L, 1e-4932L, 1e-4950L, 1.5L, 2.5L,
		LDBL_MAX, LDBL_MIN, LDBL_EPSILON, LDBL_TRUE_MIN, INFINITY, NAN, M_PI, M_PI_2, 0.785398163397448309615660845819875721L,
		11356, 11357, 16383, 16384, 16445, 100, 1755, 1756, 0x1p31L, 0x1p32L, 0x1p62L, 0x1p63L, 0x1p64L, 0x1p112L, 0x1p113L,
		0x1.ffffffffffffffffffffffffffffp-1L, 0x1.0000000000000000000000000001p0L,
	};
	for (int i = 0; i < sizeof some / sizeof some[0]; i++) {
		x[nx++] = some[i];
		x[nx++] = -some[i];
	}
	while (nx < 400) {
		uint64_t r = rnd();
		V v = { .w = { rnd(), rnd() >> 16 | (r & 1) << 63 | (uint64_t)(r & 2 ? 0x3fff - 12 + (r >> 8) % 24 : 0x3fff - 120 + (r >> 8) % 240) << 48 } };
		if (r & 4) v.w[0] = 0;
		x[nx++] = v.q;
	}
}

#define EACH_MODE for (int m = 0; m < 4; m++)
static void report(const char *name)
{
	fesetround(FE_TONEAREST);
	printf("%-12s %016llx\n", name, (unsigned long long)sum);
	sum = 0;
}

static void one(const char *name, Q (*volatile f)(Q))
{
	EACH_MODE for (int i = 0; i < nx; i++) { start(modes[m]); addq(f(x[i])); stop(); }
	report(name);
}
static void two(const char *name, Q (*volatile f)(Q, Q))
{
	EACH_MODE for (int i = 0; i < nx; i++) for (int j = m; j < nx; j += 19) { start(modes[m]); addq(f(x[i], x[j])); stop(); }
	report(name);
}
static void whole(const char *name, long (*volatile f)(Q))
{
	EACH_MODE for (int i = 0; i < nx; i++) { start(modes[m]); add(f(x[i])); stop(); }
	report(name);
}
static long long_llrint(Q q) { return llrintl(q); }
static long long_llround(Q q) { return llroundl(q); }
static long int_ilogb(Q q) { return ilogbl(q); }
static long classes(Q q) { return fpclassify(q) * 64 + isnan(q) * 32 + isinf(q) * 16 + isfinite(q) * 8 + isnormal(q) * 4 + (signbit(q) != 0); }
static void complex1(const char *name, C (*volatile f)(C))
{
	for (int i = 0; i < nx; i++) for (int j = i % 23; j < nx; j += 23) {
		start(FE_TONEAREST);
		C z = f(CMPLXL(x[i], x[j]));
		stop();
		addc(z);
	}
	report(name);
}

int main(void)
{
	operands();
#define ONE(f) one(#f, f);
	ONE(acosl) ONE(asinl) ONE(atanl) ONE(cosl) ONE(sinl) ONE(tanl) ONE(acoshl) ONE(asinhl) ONE(atanhl) ONE(coshl) ONE(sinhl) ONE(tanhl)
	ONE(expl) ONE(exp2l) ONE(expm1l) ONE(logl) ONE(log2l) ONE(log10l) ONE(log1pl) ONE(logbl) ONE(cbrtl) ONE(sqrtl) ONE(erfl) ONE(erfcl)
	ONE(lgammal) ONE(tgammal) ONE(ceill) ONE(floorl) ONE(truncl) ONE(rintl) ONE(roundl) ONE(nearbyintl) ONE(fabsl)
#define TWO(f) two(#f, f);
	TWO(atan2l) TWO(powl) TWO(hypotl) TWO(fmodl) TWO(remainderl) TWO(copysignl) TWO(nextafterl) TWO(fdiml) TWO(fmaxl) TWO(fminl)
	whole("lrintl", lrintl);
	whole("lroundl", lroundl);
	whole("llrintl", long_llrint);
	whole("llroundl", long_llround);
	whole("ilogbl", int_ilogb);
	whole("classes", classes);

	Q (*volatile f3)(Q, Q, Q) = fmal;
	EACH_MODE for (int i = 0; i < nx; i += 3) for (int j = m; j < nx; j += 13) for (int k = j % 17; k < nx; k += 17) {
		start(modes[m]); addq(f3(x[i], x[j], x[k])); stop();
		/* A sum that cancels. */
		start(modes[m]); addq(f3(x[i], x[j], -(x[i] * x[j]))); stop();
	}
	report("fmal");
	Q (*volatile rq)(Q, Q, int *) = remquol;
	for (int i = 0; i < nx; i++) for (int j = 0; j < nx; j += 5) { int n = 0; addq(rq(x[i], x[j], &n)); add(n & 7 | n >> 31); }
	report("remquol");
	Q (*volatile fr)(Q, int *) = frexpl, (*volatile mo)(Q, Q *) = modfl, (*volatile sc)(Q, int) = scalbnl;
	double (*volatile nt)(double, Q) = nexttoward;
	for (int i = 0; i < nx; i++) {
		int n = 0;
		Q w;
		addq(fr(x[i], &n));
		add(isfinite(x[i]) ? n : 0);
		addq(mo(x[i], &w));
		addq(w);
		for (int j = -33000; j <= 33000; j += 1111) addq(sc(x[i], j));
		double d = nt(1.5, x[i]);
		uint64_t b;
		memcpy(&b, &d, 8);
		add(b);
	}
	report("parts");

#define COMPLEX(f) complex1(#f, f);
	COMPLEX(csqrtl) COMPLEX(cexpl) COMPLEX(clogl) COMPLEX(csinl) COMPLEX(ccosl) COMPLEX(ctanl) COMPLEX(csinhl) COMPLEX(ccoshl)
	COMPLEX(ctanhl) COMPLEX(casinl) COMPLEX(cacosl) COMPLEX(catanl) COMPLEX(casinhl) COMPLEX(cacoshl) COMPLEX(catanhl) COMPLEX(cprojl) COMPLEX(conjl)
	C (*volatile pw)(C, C) = cpowl;
	Q (*volatile ab)(C) = cabsl, (*volatile ar)(C) = cargl;
	for (int i = 0; i + 3 < nx; i++) {
		C z = pw(CMPLXL(x[i], x[i + 1]), CMPLXL(x[i + 2], x[i + 3]));
		addc(z);
		addq(ab(CMPLXL(x[i], x[i + 1])));
		addq(ar(CMPLXL(x[i], x[i + 1])));
	}
	report("cpowl");

	/* Input and output, narrow and wide. */
	static const char *const formats[] = { "%La", "%Lg", "%.0Lf", "%.36Lg", "%+30.10Le", "%-20.3Lf|", "%.5La", "%#.0Lg", "%LG", "%LA" };
	static char s[20000];
	static wchar_t ws[20000];
	for (int f = 0; f < sizeof formats / sizeof formats[0]; f++) {
		wchar_t wf[20];
		mbstowcs(wf, formats[f], 20);
		EACH_MODE for (int i = 0; i < nx; i++) {
			start(modes[m]);
			int n = snprintf(s, sizeof s, formats[f], x[i]);
			for (int k = 0; k < n; k++) add(s[k]);
			n = swprintf(ws, 20000, wf, x[i]);
			for (int k = 0; k < n; k++) add(ws[k]);
		}
	}
	report("printf");
	EACH_MODE for (int i = 0; i < nx; i++) for (int f = 0; f < 5; f++) {
		static const char *const forms[] = { "%La", "%.36Lg", "%.20Le", "%.60Le", "%.35La" };
		Q v = 0, w = 0, u = 0;
		fesetround(FE_TONEAREST);
		snprintf(s, sizeof s, forms[f], x[i]);
		mbstowcs(ws, s, 20000);
		start(modes[m]);
		addq(strtold(s, 0));
		sscanf(s, "%Lf", &v);
		swscanf(ws, L"%Lf", &w);
		u = wcstold(ws, 0);
		stop();
		addq(v);
		addq(w);
		addq(u);
	}
	report("scanf");
	return 0;
}
