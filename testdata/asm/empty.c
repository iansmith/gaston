#include <stdio.h>
#include <string.h>

#define N __attribute__((noinline))

/* An output that nothing is tied to has what its register holds: the program
   can only see that nothing else changes. */
struct S1 { char c; };
struct S2 { int a, b; };
struct S4 { char c[4]; };
struct F2 { float a, b; };
struct L2 { long a, b; };
struct S3 { int a, b, c; };
union U { int i; float f; };
struct around { long before; union { char c; short s; int i; struct S2 p; double d; float f; struct S4 c4; } u; long after; };

#define UNDEF(constraint, member) do { \
	struct around x; memset(&x, 0x55, sizeof x); \
	asm("" : constraint(x.u.member)); \
	char *p = (char *)&x; int i, bad = 0; \
	for (i = 0; i < sizeof x; i++) \
		if ((i < 8 || i >= 8 + sizeof x.u.member) && p[i] != 0x55) bad++; \
	printf("%d", bad); } while (0)

N void neighbours(void)
{
	UNDEF("=r", c); UNDEF("=r", s); UNDEF("=&r", i); UNDEF("=r", p); UNDEF("=r", d); UNDEF("=r", f); UNDEF("=r", c4);
	UNDEF("=w", c); UNDEF("=w", s); UNDEF("=w", i); UNDEF("=&w", p); UNDEF("=w", d); UNDEF("=w", f); UNDEF("=w", c4);
	UNDEF("=rm", p); UNDEF("=g", d); UNDEF("=r,m", i); UNDEF("=X", i);
	printf("\n");
}

/* Mixed with others that do have a value. */
N int mixed(int x, int *p)
{
	int a, b, c, d = 4;
	struct S3 big = { 1, 2, 3 };
	asm("" : "=r"(a), "=&r"(b), "+r"(d), "=m"(*p), "+m"(big), "=r"(c) : "1"(x), "r"(p), [c] "%5"(x + 1), "i"(3), "rm"(big.a) : "x3", "memory", "cc");
	asm("" : "=r"(a) : "m"(a));
	return b * 10000 + c * 100 + d * 10 + *p + big.a + big.b + big.c;
}
N int alternatives(int x, int y)
{
	int a, b, c;
	asm("" : "=r,r"(a), "=r,r"(b), "=&r,m"(c) : "%0,r"(x), "1,1"(y), "r,r"(x));
	return a * 100 + b;
}
N int named(int x) { int a, b; asm("" : [in] "=r"(a), [out] "=r"(b) : "[out]"(x)); return b; }
N int effects(int *p) { int v[4]; int i = 0, x = 6; asm("" : "=r"(v[i++]) : "r"((*p)++)); asm("" : "=r"(v[i++]), "=r"(*p) : "0"(5), "1"(x++)); return i * 1000 + *p * 100 + v[1] * 10 + x; }

/* The register after a call holds its value. */
N long forty(void) { static volatile int calls; calls++; return 40; }
N long after_call(void) { register long r asm("x0"); forty(); asm("" : "=r"(r)); return r; }

/* A tied output has the bits of the input. */
N long dl(double d) { long r; asm("" : "=r"(r) : "0"(d)); return r; }
N int di(double d) { int r; asm("" : "=r"(r) : "0"(d)); return r; }
N double ld(long d) { double r; asm("" : "=r"(r) : "0"(d)); return r; }
N double id(int d) { double r; asm("" : "=r"(r) : "0"(d)); return r; }
N float lf(long d) { float r; asm("" : "=r"(r) : "0"(d)); return r; }
N int fi(float d) { int r; asm("" : "=r"(r) : "0"(d)); return r; }
N long fl(float d) { long r; asm("" : "=r"(r) : "0"(d)); return r; }
N double fd(float d) { double r; asm("" : "=r"(r) : "0"(d)); return r; }
N float df(double d) { float r; asm("" : "=w"(r) : "0"(d)); return r; }
N double ldw(long d) { double r; asm("" : "=w"(r) : "0"(d)); return r; }
N long dlw(double d) { long r; asm("" : "=w"(r) : "0"(d)); return r; }
N long sl(struct S2 d) { long r; asm("" : "=r"(r) : "0"(d)); return r; }
N int si(struct S2 d) { int r; asm("" : "=r"(r) : "0"(d)); return r; }
N struct S2 ls(long d) { struct S2 r; asm("" : "=r"(r) : "0"(d)); return r; }
N struct S2 is(int d) { struct S2 r; asm("" : "=r"(r) : "0"(d)); return r; }
N struct S1 is1(int d) { struct S1 r; asm("" : "=r"(r) : "0"(d)); return r; }
N struct F2 sf(struct S2 d) { struct F2 r; asm("" : "=r"(r) : "0"(d)); return r; }
N union U iu(int d) { union U r; asm("" : "=r"(r) : "0"(d)); return r; }
N int uf(union U d) { int r; asm("" : "=r"(r) : "0"(d.f)); return r; }
N _Complex float cs(struct S2 d) { _Complex float r; asm("" : "=r"(r) : "0"(d)); return r; }
N double constant(void) { double r; asm("" : "=r"(r) : "0"(5L)); return r; }
N int both(int x, double d, struct S2 s) /* and one that is undefined */
{
	int a; double b; struct S2 c; int u;
	asm("" : "=r"(a), "=r"(b), "=r"(c), "=r"(u) : "0"(x), "1"(d), "2"(s));
	return a + (int)(b * 10) + c.a * 100 + c.b * 1000;
}
N int across(int x, double d, struct S2 s)
{
	long a; long b; double c; int u;
	asm("" : "=r"(a), "=r"(b), "=r"(c), "=r"(u) : "0"(d), "1"(s), "2"(x));
	return (a == 0x3ff8000000000000) + 10 * (b == 0x400000003) + 100 * (*(long *)&c == (unsigned)x);
}

/* Aggregates in the registers of instructions. */
N struct S2 swap(struct S2 s) { asm("ror %0, %0, #32" : "+r"(s)); return s; }
N struct F2 twice(struct F2 s) { struct F2 r; asm("fadd %0.2s, %1.2s, %1.2s" : "=w"(r) : "w"(s)); return r; }
N struct L2 add2(struct L2 s) { asm("add %0.2d, %0.2d, %1.2d" : "+w"(s) : "w"(s)); return s; }
N int chars(struct S4 s) { int r; char a[4] = "abc"; asm("add %w0, %w1, %w2\n\tmov %w2, #0x41" : "=&r"(r), "+r"(s), "+r"(a)); return r + a[0] + a[1]; }

#define B(e) ({ __typeof__(e) v_ = (e); unsigned long u = 0; memcpy(&u, &v_, sizeof v_); u; })
#define P(e) printf("%s %lx\n", #e, B(e))
int main(void)
{
	struct S2 s = { -3, 4 }, s2 = { 3, 4 };
	int v = 7;
	neighbours();
	printf("%d %d %d ", mixed(5, &v), alternatives(3, 4), named(9));
	printf("%d ", effects(&v)); printf("%ld\n", after_call());
	P(dl(1.5)); P(di(1.1)); P(ld(5)); P(id(-5)); P(lf(0x123456789)); P(fi(1.5f)); P(fl(-1.5f)); P(fd(1.5f)); P(df(1.1));
	P(ldw(5)); P(dlw(1.5)); P(sl(s)); P(si(s)); P(ls(-7)); P(is(-7)); P(is1(0x141)); P(sf(s)); P(iu(-2));
	P(uf((union U){ .f = 2 })); P(cs(s)); P(constant());
	printf("%d %d\n", both(1, 2.5, s2), across(-6, 1.5, s2));
	P(swap(s)); P(twice((struct F2){ 1, 2 }));
	printf("%ld %d\n", add2((struct L2){ 3, 4 }).b, chars((struct S4){ "\1\0\0" }));
	return 0;
}
