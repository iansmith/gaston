/* Operands of asm statements: constraints, modifiers, clobbers. Prints only
   what gcc defines: not the upper half of a register whose operand is
   narrower. */
#include <stdio.h>
typedef unsigned long u64;

struct bits { unsigned a : 5; int b : 7; unsigned c : 20; };
struct pair { long a, b; };
static long global = 40;
static int calls;
static long *next(long *p) { calls++; return p + 1; }

static long widths(void)
{
	signed char sc = -3; unsigned char uc = 250; short s = -300; unsigned short us = 65000;
	int i = -70000; unsigned u = 4000000000u; long l = -5000000000; _Bool b = 1; enum { E = 7 } e = E;
	long r, sum = 0;
	__asm__("sxtb %0, %w1" : "=r"(r) : "r"(sc)); sum += r; printf("%ld ", r);
	__asm__("uxtb %w0, %w1" : "=r"(r) : "r"(uc)); sum += r; printf("%ld ", r);
	__asm__("sxth %x0, %w1" : "=r"(r) : "r"(s)); sum += r; printf("%ld ", r);
	__asm__("uxth %w0, %w1" : "=r"(r) : "r"(us)); sum += r; printf("%ld ", r);
	__asm__("sxtw %0, %w1" : "=r"(r) : "r"(i)); sum += r; printf("%ld ", r);
	__asm__("mov %w0, %w1" : "=r"(r) : "r"(u)); sum += r; printf("%ld ", r);
	__asm__("add %0, %1, #1" : "=r"(r) : "r"(l)); sum += r; printf("%ld ", r);
	__asm__("add %w0, %w1, %w2" : "=r"(r) : "r"(b), "r"(e)); sum += r; printf("%ld\n", r);
	/* A narrow output takes the low bits only. */
	__asm__("mov %0, #-1" : "=r"(sc)); __asm__("mov %0, #-1" : "=r"(us)); __asm__("mov %0, #-1" : "=r"(i));
	__asm__("mov %w0, #258" : "=r"(uc));
	printf("%d %d %d %d\n", sc, us, i, uc);
	/* 32-bit instructions clear the upper half. */
	r = -1;
	__asm__("add %w0, %w0, #1" : "+r"(r)); printf("%ld ", r);
	r = -1;
	__asm__("add %w0, %w0, #0" : "+r"(r)); printf("%ld\n", r);
	return sum;
}

static void memory(void)
{
	long a[4] = { 1, 2, 3, 4 }, r, *p = a;
	int w = 5; unsigned char c[3] = { 7, 8, 9 };
	struct pair s = { 10, 20 };
	__asm__("ldr %0, %1" : "=r"(r) : "m"(a[2])); printf("%ld ", r);
	__asm__("ldr %0, %1" : "=r"(r) : "Q"(global)); printf("%ld ", r);
	__asm__("str %1, %0" : "=m"(a[1]) : "r"(77L)); printf("%ld ", a[1]);
	__asm__("ldr %w1, %0\n\tadd %w1, %w1, #1\n\tstr %w1, %0" : "+m"(w), "=&r"(r)); printf("%d ", w);
	__asm__("ldrb %w0, %1" : "=r"(r) : "m"(c[1])); printf("%ld ", r);
	__asm__("ldp %0, %x1, %2" : "=&r"(r), "=r"(p) : "Q"(s)); printf("%ld %ld ", r, (long)p);
	p = a;
	__asm__("str xzr, [%0], #8" : "+r"(p) : : "memory"); printf("%ld %d ", a[0], (int)(p - a));
	/* The address is evaluated once, and before the asm changes the pointer. */
	__asm__("mov %0, #5\n\tmov %1, #0" : "=&r"(*next(p)), "=&r"(p)); printf("%ld %d %d\n", a[2], p == 0, calls);
	__asm__("" : "+m"(a[0]) : "m"(*next(a))); printf("%d\n", calls);
}

static void immediates(void)
{
	long r, x = 100;
	__asm__("add %0, %1, %2" : "=r"(r) : "r"(x), "I"(4095)); printf("%ld ", r);
	__asm__("add %0, %1, %2" : "=r"(r) : "r"(x), "I"(8192)); printf("%ld ", r);
	__asm__("sub %0, %1, #%c2" : "=r"(r) : "r"(x), "i"(3 * 4)); printf("%ld ", r);
	__asm__("add %0, %1, %2" : "=r"(r) : "r"(x), "rI"(x)); printf("%ld ", r);
	__asm__("add %0, %1, %2" : "=r"(r) : "r"(x), "rI"(100000)); printf("%ld ", r);
	__asm__("add %0, %1, #%2" : "=r"(r) : "r"(x), "J"(-7)); printf("%ld ", r);
	__asm__("and %w0, %w1, %2" : "=r"(r) : "r"(x), "K"(0xffffff00)); printf("%ld ", r);
	__asm__("orr %0, %1, %2" : "=r"(r) : "r"(x), "L"(0xff00ff00ff00ff00)); printf("%lx ", r);
	__asm__("mov %0, %1" : "=r"(r) : "N"(0x12340000)); printf("%lx ", r);
	__asm__("lsl %0, %1, %2" : "=r"(r) : "r"(x), "n"(sizeof(long))); printf("%ld ", r);
	__asm__("adds %x0, %x1, %x2" : "=r"(r) : "rZ"(0), "rZ"(x)); printf("%ld ", r);
	__asm__("mov %0, %1" : "=r"(r) : "rZ"(0)); printf("%ld ", r);
	__asm__("mov %w0, %w1" : "=r"(r) : "Z"(0)); printf("%ld\n", r);
}

static void ties(void)
{
	long r, q; int i = -9; short h = -2; void *p; char c = 'x';
	__asm__("add %0, %0, #1" : "=r"(r) : "0"(41L)); printf("%ld ", r);
	__asm__("add %0, %0, #1" : "=r"(r) : "0"(i)); printf("%d ", (int)r);
	__asm__("add %[out], %[out], %[n]" : [out] "=r"(r) : [n] "r"(5L), "[out]"(6L)); printf("%ld ", r);
	__asm__("sub %0, %1, %0\n\tadd %1, %1, #1" : "=r"(r), "=r"(q) : "1"(20L), "0"(3L)); printf("%ld %ld ", r, q);
	__asm__("add %0, %0, #8" : "=r"(p) : "0"(&global)); printf("%d ", p == &global + 1);
	__asm__("add %w0, %w0, #1" : "=r"(c) : "0"(c)); printf("%c ", c);
	__asm__("neg %w0, %w0" : "+r"(h)); printf("%d\n", h);
}

/* More operands than there are registers that need no saving, and clobbers of
   those a function has to preserve. */
static long many(long a, long b, long c, long d, long e, long f, long g, long h)
{
	long s, t, u = 3, v = 4;
	__asm__("add %0, %4, %5\n\tadd %0, %0, %6, lsl #1\n\tadd %0, %0, %7, lsl #2\n\tadd %0, %0, %8, lsl #3\n\t"
	        "add %0, %0, %9, lsl #4\n\tadd %0, %0, %10, lsl #5\n\tadd %0, %0, %11, lsl #6\n\t"
	        "add %1, %12, %13\n\tadd %1, %1, %14\n\tadd %1, %1, %15\n\tadd %2, %2, %0\n\tadd %3, %3, %1"
	        : "=&r"(s), "=&r"(t), "+&r"(u), "+&r"(v)
	        : "r"(a), "r"(b), "r"(c), "r"(d), "r"(e), "r"(f), "r"(g), "r"(h), "r"(a + 1), "r"(b + 1), "r"(c + 1), "r"(d + 1));
	return s * 1000000 + t * 10000 + u + v;
}

static long clobbers(long a)
{
	__asm__("mov x19, %0\n\tmov x20, #7\n\tmov x28, #9\n\tmov x9, #1\n\tmov w30, #1\n\tmov x16, #2\n\tadd x19, x19, x20\n\tadd x19, x19, x28\n\tmov %0, x19"
	        : "+r"(a) : : "x19", "w20", "x28", "x9", "x30", "x16", "x17", "x18", "v0", "d8", "q31", "cc", "memory");
	return a;
}

static long keep(long a)
{
	/* The caller's values in the registers that clobbers() uses survive it. */
	long r, s;
	__asm__("mov x21, %1\n\tmov %0, x21" : "=r"(r) : "r"(a) : "x0", "x1", "x2", "x3", "x4", "x5", "x6", "x7", "x8", "x12", "x13", "x14", "x15", "x21");
	s = clobbers(r);
	return r * 1000 + s;
}

static void lvalues(void)
{
	struct bits b = { 1, 2, 3 };
	static long st = 6; long a[3] = { 0 }; int i = 0; volatile long v = 3; long r;
	__asm__("mov %w0, #0x1f\n\tmov %w1, #-1\n\tmov %w2, #0xfffff" : "=r"(b.a), "=r"(b.b), "=r"(b.c));
	printf("%u %d %u ", b.a, b.b, b.c);
	__asm__("add %w0, %w0, #1" : "+r"(b.b)); printf("%d ", b.b);
	__asm__("add %0, %0, #1" : "+r"(st)); __asm__("add %0, %0, #1" : "+r"(global)); printf("%ld %ld ", st, global);
	__asm__("mov %0, #1\n\tmov %1, #2" : "=r"(a[i++]), "=r"(a[i++])); printf("%ld %ld %d ", a[0] + a[1], a[2], i);
	__asm__("add %0, %0, %1" : "+r"(v) : "r"(v)); printf("%ld ", v);
	__asm__("add %0, %1, %2" : "=r"(r) : "r"(({ long t; __asm__("mov %0, #30" : "=r"(t)); t; })), "r"(({ long t; __asm__("mov %0, #12" : "=r"(t)); t; })));
	printf("%ld\n", r);
}

static inline long recursive(long n)
{
	long r;
	if (n == 0) return 0;
	__asm__("add %0, %1, %2" : "=r"(r) : "r"(recursive(n - 1)), "r"(n) : "x19", "x20");
	return r;
}

int main(void)
{
	long (*fp)(long) = recursive, r;
	printf("%ld\n", widths());
	memory();
	immediates();
	ties();
	printf("%ld\n", many(1, 2, 3, 4, 5, 6, 7, 8));
	printf("%ld\n", keep(11));
	lvalues();
	printf("%ld\n", fp(100));
	__asm__("mov %0, #100 // a hundred\n\tadd %0, %0, #1 ; add %0, %0, #1 /* and\n two */\n# end" : "=r"(r));
	printf("%ld\n", r);
	__asm__("ADD %0, %0, #(1 + 2 * 3)" : "+r"(r)); printf("%ld\n", r);
	return 0;
}
