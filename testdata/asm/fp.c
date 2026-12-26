/* Operands of asm statements in SIMD&FP registers, and floating-point values
   in general ones. */
#include <stdio.h>
#include <string.h>

struct s { float f; double d; } pair = { 1.5f, 2.25 };
double table[4] = { 1, 2, 3, 4 };

static __attribute__((noinline)) double keeps(double a)
{
	/* The caller's halves of V8 to V15 are kept. */
	asm("fmov d8, %d0\n fadd d9, d8, d8\n fmov %d0, d9" : "+w"(a) : : "v8", "d9");
	return a;
}

int main(void)
{
	double d = 3.5, e = 0.25, r;
	float f = 1.25f, g;
	long l;
	int i;
	long double q = 1.75L, p;

	asm("fadd %d0, %d1, %d2" : "=w"(r) : "w"(d), "w"(e));
	printf("%g\n", r);
	asm("fmul %s0, %s1, %s1" : "=w"(g) : "w"(f));
	printf("%g\n", g);
	asm("fcvt %d0, %s1" : "=w"(r) : "w"(f));
	printf("%g\n", r);
	asm("fmadd %d0, %d1, %d2, %d0" : "+w"(r) : "w"(d), "w"(e));
	printf("%g\n", r);
	asm("fmov %0, %d1" : "=r"(l) : "w"(d));
	printf("%#lx\n", l);
	asm("fmov %w0, %s1" : "=r"(i) : "w"(pair.f));
	printf("%#x\n", i);
	asm("fmov %d0, %1" : "=w"(pair.d) : "r"(0x4008000000000000));
	printf("%g\n", pair.d);
	/* The bits of a floating-point value in a general register, both ways. */
	asm("mov %0, %1" : "=r"(l) : "r"(d));
	printf("%#lx\n", l);
	asm("mov %w0, %w1" : "=r"(i) : "r"(f));
	printf("%#x\n", i);
	asm("mov %0, %1" : "=r"(r) : "r"(l));
	printf("%g\n", r);
	asm("add %w0, %w0, #1" : "+r"(g));
	printf("%.9g\n", g);
	/* Tied operands, and the largest and the smallest set of registers. */
	asm("fsqrt %d0, %d1" : "=w"(r) : "0"(16.0));
	printf("%g\n", r);
	asm("fmla %0.2d, %1.2d, %2.d[1]\n mov %0.d[1], xzr" : "+w"(r) : "w"(d), "x"((long double)0));
	printf("%g\n", r);
	asm("fmul %s0, %s1, %2.s[0]" : "=w"(g) : "w"(f), "y"(f));
	printf("%g\n", g);
	/* All 128 bits. */
	asm("mov %0.16b, %1.16b" : "=w"(p) : "w"(q));
	printf("%d\n", p == q);
	__int128 w = ((__int128)5 << 64) | 7, v;
	asm("ext %0.16b, %1.16b, %1.16b, #8" : "=w"(v) : "w"(w));
	printf("%ld %ld\n", (long)v, (long)(v >> 64));
	/* Integers, as for a count of bits. */
	unsigned long n = 0xff00ff;
	asm("cnt %0.8b, %0.8b\n addv %b0, %0.8b" : "+w"(n));
	printf("%lu\n", n);
	/* Vectors through memory. */
	asm("ld1 {v0.2d, v1.2d}, [%0]\n fadd v0.2d, v0.2d, v1.2d\n st1 {v0.2d}, [%0]" : : "r"(table) : "v0", "v1", "memory");
	printf("%g %g %g\n", table[0], table[1], table[2]);
	asm("fadd %d0, %d0, %d0" : "+w"(table[3]));
	printf("%g\n", table[3]);
	r = 10;
	printf("%g %g\n", keeps(4) + r, keeps(1.5) * d);
	asm("mov %0, #7" : "=X"(l));
	printf("%ld\n", l);
	asm("fmov %d0, #2.0" : "=w"(r) : "X"(3), "X"(1.0) : "memory");
	printf("%g\n", r);
	return 0;
}
