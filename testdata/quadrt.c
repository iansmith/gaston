/* Compares the routines of quadrt.go, whose names begin with "g" here, with
   those of libgcc: the result's bits and the exceptions, in every rounding
   mode, for all pairs of chosen operands and for random ones. The argument is
   the number of random operands for each routine and mode, and the second the
   seed. Compiled by gcc. */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef long double Q;
typedef unsigned long long u64;
typedef __int128 ti;
typedef unsigned __int128 uti;
typedef union { Q q; struct { u64 lo, hi; } b; uti u; } V;
typedef struct { V re, im; } R;

static u64 state = 88172645463325252ull;
static u64 rnd(void) { state ^= state << 13; state ^= state >> 7; state ^= state << 17; return state * 0x2545F4914F6CDD1Dull; }

static void setrm(u64 rm) { __asm__ volatile("msr fpcr, %0\n\tisb" : : "r"(rm << 22)); }
static void clear(void) { __asm__ volatile("msr fpsr, xzr"); }
static unsigned flags(void) { u64 v; __asm__ volatile("mrs %0, fpsr" : "=r"(v)); return v & 0x9f; }

static int bad;
static long count;
static void differ(const char *name, int rm, const V *a, int n, R x, unsigned fx, R y, unsigned fy)
{
	if (++bad > 40) exit(1);
	printf("%s rm=%d", name, rm);
	for (int i = 0; i < n; i++) printf(" %016llx:%016llx", a[i].b.hi, a[i].b.lo);
	printf("\n  ours %016llx:%016llx %016llx:%016llx flags %02x\n  gcc  %016llx:%016llx %016llx:%016llx flags %02x\n",
		x.re.b.hi, x.re.b.lo, x.im.b.hi, x.im.b.lo, fx, y.re.b.hi, y.re.b.lo, y.im.b.hi, y.im.b.lo, fy);
}

#define BIN(op) extern Q __##op(Q, Q), g__##op(Q, Q); \
	static void t_##op(const V *a, R *x, R *y, int ours) { if (ours) x->re.q = g__##op(a[0].q, a[1].q); else y->re.q = __##op(a[0].q, a[1].q); }
#define CMP(op) extern int __##op(Q, Q), g__##op(Q, Q); \
	static void t_##op(const V *a, R *x, R *y, int ours) { if (ours) x->re.u = g__##op(a[0].q, a[1].q); else y->re.u = __##op(a[0].q, a[1].q); }
#define FROM(op, T) extern T __##op(Q), g__##op(Q); \
	static void t_##op(const V *a, R *x, R *y, int ours) { if (ours) x->re.u = (uti)g__##op(a[0].q); else y->re.u = (uti)__##op(a[0].q); }
#define TO(op, T) extern Q __##op(T), g__##op(T); \
	static void t_##op(const V *a, R *x, R *y, int ours) { if (ours) x->re.q = g__##op((T)a[0].u); else y->re.q = __##op((T)a[0].u); }
/* The values of the narrower types go by their bits in the register. */
#define NARROW(op, T, I, mask) extern T __##op(Q), g__##op(Q); \
	static void t_##op(const V *a, R *x, R *y, int ours) { union { T f; I i; } v; v.f = ours ? g__##op(a[0].q) : __##op(a[0].q); (ours ? x : y)->re.u = v.i & mask; }
#define WIDEN(op, T, I) extern Q __##op(T), g__##op(T); \
	static void t_##op(const V *a, R *x, R *y, int ours) { union { T f; I i; } v; v.i = (I)a[0].u; if (ours) x->re.q = g__##op(v.f); else y->re.q = __##op(v.f); }
#define COMPLEX(op) extern _Complex long double __##op(Q, Q, Q, Q), g__##op(Q, Q, Q, Q); \
	static void t_##op(const V *a, R *x, R *y, int ours) { _Complex long double z = ours ? g__##op(a[0].q, a[1].q, a[2].q, a[3].q) : __##op(a[0].q, a[1].q, a[2].q, a[3].q); \
		R *r = ours ? x : y; r->re.q = __real__ z; r->im.q = __imag__ z; }

BIN(addtf3) BIN(subtf3) BIN(multf3) BIN(divtf3)
extern Q __negtf2(Q), g__negtf2(Q);
static void t_negtf2(const V *a, R *x, R *y, int ours) { if (ours) x->re.q = g__negtf2(a[0].q); else y->re.q = __negtf2(a[0].q); }
CMP(eqtf2) CMP(netf2) CMP(lttf2) CMP(letf2) CMP(gttf2) CMP(getf2) CMP(unordtf2)
FROM(fixtfsi, int) FROM(fixtfdi, long) FROM(fixtfti, ti)
FROM(fixunstfsi, unsigned) FROM(fixunstfdi, unsigned long) FROM(fixunstfti, uti)
TO(floatsitf, int) TO(floatditf, long) TO(floattitf, ti)
TO(floatunsitf, unsigned) TO(floatunditf, unsigned long) TO(floatuntitf, uti)
NARROW(trunctfdf2, double, u64, ~0ull) NARROW(trunctfsf2, float, unsigned, ~0u)
NARROW(trunctfhf2, float, unsigned, 0xffff) NARROW(trunctfbf2, float, unsigned, 0xffff)
WIDEN(extenddftf2, double, u64) WIDEN(extendsftf2, float, unsigned)

extern Q __extendhftf2(float), g__extendhftf2(float);
static void t_extendhftf2(const V *a, R *x, R *y, int ours) { union { float f; unsigned i; } v; v.i = a[0].u & 0xffff; if (ours) x->re.q = g__extendhftf2(v.f); else y->re.q = __extendhftf2(v.f); }
extern Q __powitf2(Q, int), g__powitf2(Q, int);
static void t_powitf2(const V *a, R *x, R *y, int ours) { if (ours) x->re.q = g__powitf2(a[0].q, (int)a[1].u); else y->re.q = __powitf2(a[0].q, (int)a[1].u); }
COMPLEX(multc3) COMPLEX(divtc3)

enum { QUADS, INTS, F64, F32, F16, POWER };
static const struct { const char *name; void (*f)(const V *, R *, R *, int); int n, kind; } tests[] = {
#define T(op, n, kind) {#op, t_##op, n, kind},
	T(addtf3, 2, QUADS) T(subtf3, 2, QUADS) T(multf3, 2, QUADS) T(divtf3, 2, QUADS) T(negtf2, 1, QUADS)
	T(eqtf2, 2, QUADS) T(netf2, 2, QUADS) T(lttf2, 2, QUADS) T(letf2, 2, QUADS) T(gttf2, 2, QUADS) T(getf2, 2, QUADS) T(unordtf2, 2, QUADS)
	T(fixtfsi, 1, QUADS) T(fixtfdi, 1, QUADS) T(fixtfti, 1, QUADS) T(fixunstfsi, 1, QUADS) T(fixunstfdi, 1, QUADS) T(fixunstfti, 1, QUADS)
	T(floatsitf, 1, INTS) T(floatditf, 1, INTS) T(floattitf, 1, INTS) T(floatunsitf, 1, INTS) T(floatunditf, 1, INTS) T(floatuntitf, 1, INTS)
	T(trunctfdf2, 1, QUADS) T(trunctfsf2, 1, QUADS) T(trunctfhf2, 1, QUADS) T(trunctfbf2, 1, QUADS)
	T(extenddftf2, 1, F64) T(extendsftf2, 1, F32) T(extendhftf2, 1, F16)
	T(powitf2, 2, POWER) T(multc3, 4, QUADS) T(divtc3, 4, QUADS)
};

static void run(int t, int rm, const V *a)
{
	R x, y;
	memset(&x, 0, sizeof x);
	memset(&y, 0, sizeof y);
	setrm(rm);
	clear();
	tests[t].f(a, &x, &y, 1);
	unsigned fx = flags();
	clear();
	tests[t].f(a, &x, &y, 0);
	unsigned fy = flags();
	setrm(0);
	count++;
	if (memcmp(&x, &y, sizeof x) || fx != fy) differ(tests[t].name, rm, a, tests[t].n, x, fx, y, fy);
}

static V table[400];
static int size;
static void put(u64 hi, u64 lo) { table[size].b.hi = hi; table[size++].b.lo = lo; }

/* The exponents where something happens, of every type. */
static const int exponents[] = {
	0, 1, 2, 112, 113, 114, 0x1fff, 0x2000, 0x3c00 - 52, 0x3c00 - 53, 0x3c00 - 51, 0x3c00, 0x3c01, 0x3f80 - 23, 0x3f80, 0x3f81,
	0x3f80 - 7, 0x3f80 - 8, 0x3ff0 - 10, 0x3ff0 - 11, 0x3ff0, 0x3ff1, 0x3f8f, 0x3ffd, 0x3ffe, 0x3fff, 0x4000, 0x400e, 0x400f,
	0x3fff + 30, 0x3fff + 31, 0x3fff + 32, 0x3fff + 62, 0x3fff + 63, 0x3fff + 64, 0x3fff + 111, 0x3fff + 112, 0x3fff + 113,
	0x3fff + 126, 0x3fff + 127, 0x3fff + 128, 0x407e, 0x407f, 0x43fe, 0x43ff, 0x5ffe, 0x7f8d, 0x7ffd, 0x7ffe, 0x7fff,
};
#define COUNT(a) (int)(sizeof(a) / sizeof(a)[0])

static u64 sparse(void) /* long runs of equal bits */
{
	u64 r = rnd(), v = r & 1 ? ~0ull : 0;
	for (int i = 0; i < 3; i++) { r = rnd(); if (r & 64) v ^= ~0ull >> (r & 63); if (r & 128) v ^= 1ull << (r >> 8 & 63); }
	return v;
}
static V quad(void)
{
	V v;
	u64 r = rnd();
	int e = r & 1 ? exponents[(r >> 8) % COUNT(exponents)] : r & 2 ? 0x3fff + (int)((r >> 8) % 260) - 130 : r >> 8 & 0x7fff;
	if ((r >> 32 & 31) == 0) return table[(r >> 40) % size];
	v.b.lo = r & 4 ? rnd() : sparse();
	v.b.hi = (r & 8 ? rnd() : sparse()) & 0xffffffffffff;
	v.b.hi |= (u64)(e & 0x7fff) << 48 | (r & 16) << 59;
	return v;
}
/* An operand close to a in exponent or in value. */
static V near(V a)
{
	u64 r = rnd();
	V v = quad();
	if (r & 1) return v;
	if (r & 2) v.u = a.u + (int)((r >> 8) % 9) - 4;
	else v.b.hi = (v.b.hi & 0xffffffffffff) | ((a.b.hi >> 48 & 0x7fff) + (r >> 8) % 7 - 3 & 0x7fff) << 48;
	v.b.hi ^= (r & 4) << 61;
	return v;
}
static V integer(void)
{
	u64 r = rnd();
	V v;
	v.b.lo = r & 1 ? rnd() : sparse();
	v.b.hi = r & 2 ? rnd() : sparse();
	v.u >>= (r >> 8) & 127;
	if (r & 4) v.u = -v.u;
	return v;
}

int main(int argc, char **argv)
{
	long random = argc > 1 ? atol(argv[1]) : 1000;
	if (argc > 2) state ^= strtoull(argv[2], 0, 0) * 0x9E3779B97F4A7C15ull;
	for (int i = 0; i < COUNT(exponents); i++) {
		u64 e = (u64)exponents[i] << 48;
		put(e, 0);
		put(e, 1);
		put(e | 0xffffffffffff, ~0ull);
		if (i % 4 == 0) put(e | 0x800000000000, 0);
	}
	put(0x7fff400000000000, 0);
	put(0x7fff800000000000, 0);
	put(0x7fffc00000000000, 5);
	put(0x7fff000000000000, 0x8000000000000000);
	put(0x401dffffffffffff, 0xffffffff00000000);
	put(0x401dffffffffffff, 0x8000000000000000);
	put(0x401dfffffffd0000, 0);
	put(0x401dffffffff0000, 0);
	for (int i = 0, n = size; i < n; i++) put(table[i].b.hi | 1ull << 63, table[i].b.lo);
	/* A few for the routines with four operands. */
	static const u64 few[] = { 0, 1, 0x0001000000000000, 0x3f8effffffffffff, 0x3fff000000000000, 0x4000800000000000,
		0x7ffdffffffffffff, 0x7ffe000000000000, 0x7fff000000000000, 0x7fff800000000001, 0x7fff000000000001 };
	for (int t = 0; t < COUNT(tests); t++) {
		for (int rm = 0; rm < 4; rm++) {
			V a[4];
			if (tests[t].n == 4) {
				for (int i = 0; i < 22 * 22 * 22 * 22; i++) {
					for (int j = 0, k = i; j < 4; j++, k /= 22) { a[j].b.hi = few[k % 22 % 11] | (u64)(k % 22 / 11) << 63; a[j].b.lo = 0; }
					if (rm == 0 || i % 7 == rm) run(t, rm, a);
				}
			} else if (tests[t].kind == QUADS) {
				for (int i = 0; i < size; i++)
					for (int j = 0; j < (tests[t].n == 2 ? size : 1); j++) { a[0] = table[i]; a[1] = table[j]; run(t, rm, a); }
			} else if (tests[t].kind == F16) {
				for (int i = 0; i < 65536; i++) { a[0].u = i; run(t, rm, a); }
			} else if (tests[t].kind == INTS) {
				for (int i = 0; i < 128; i++)
					for (int d = -2; d <= 2; d++) { a[0].u = ((uti)1 << i) + d; run(t, rm, a); a[0].u = -a[0].u; run(t, rm, a); }
			} else if (tests[t].kind == POWER) {
				for (int i = 0; i < size; i++)
					for (int j = -9; j <= 9; j++) { a[0] = table[i]; a[1].u = j; run(t, rm, a); a[1].u = (1u << 31) + j; run(t, rm, a); }
			}
			for (long i = 0; i < random; i++) {
				a[0] = quad();
				for (int j = 1; j < 4; j++) a[j] = near(a[rnd() % j]);
				u64 r = rnd();
				switch (tests[t].kind) {
				case INTS: a[0] = integer(); break;
				case F64: a[0].b.lo = r & 1 ? sparse() : rnd(); if (r & 6) break; a[0].b.lo &= 0x800fffffffffffff; a[0].b.lo |= r & 8 ? 0x7ff0000000000000 : 0; break;
				case F32: a[0].b.lo = (r & 1 ? sparse() : rnd()) & 0xffffffff; if (r & 6) break; a[0].b.lo &= 0x807fffff; a[0].b.lo |= r & 8 ? 0x7f800000 : 0; break;
				case POWER: a[1].u = (int)((r >> 8) % 401) - 200; break;
				}
				if (tests[t].kind == POWER && (r & 1)) a[0].b.hi = (a[0].b.hi & 0x8000ffffffffffff) | (r & 2 ? 0x3ffeull : 0x3fffull) << 48;
				run(t, rm, a);
			}
		}
	}
	if (!bad) printf("ok %ld\n", count);
	return bad != 0;
}
