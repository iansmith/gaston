/* Variables bound to registers, as operands of asm statements: system calls,
   and calls that no declaration of C describes. */
#include <stdio.h>
#include <string.h>

static long syscall3(long n, long a, long b, long c)
{
	register long x8 __asm__("x8") = n;
	register long x0 __asm__("x0") = a;
	register long x1 __asm__("x1") = b;
	register long x2 __asm__("x2") = c;
	__asm__ __volatile__("svc 0" : "=r"(x0) : "r"(x8), "0"(x0), "r"(x1), "r"(x2) : "memory", "cc");
	return x0;
}

static long syscall1(long n, long a)
{
	register long x8 asm("w8") = n, x0 asm("x0") = a;
	asm volatile("svc #0" : "+r"(x0) : "r"(x8) : "memory");
	return x0;
}

/* The arguments in registers of its own: x3 and d9 in, x20 out. */
asm(".text\noddasm: fcvtzs x20, d9\n add x20, x20, x3\n fmov d10, x20\n ret");

static __attribute__((noinline)) long odd(long a, double d)
{
	register long in asm("x3") = a;
	register double fp asm("d9") = d;
	register long out asm("x20");
	register double raw asm("v10");
	long other;
	asm("bl oddasm\n mov %2, #1" : "=r"(out), "=w"(raw), "=r"(other) : "r"(in), "w"(fp) : "x30");
	double copy = raw;
	long bits;
	memcpy(&bits, &copy, 8);
	return out * 100 + bits + other;
}

/* The names say where the operands are, whatever the template does with them. */
static int places(int v)
{
	register int a asm("w21") = v, b asm("x5");
	asm("add w5, w21, #1" : "=r"(b) : "r"(a));
	a += b; /* a variable like any other */
	for (register int i asm("x7") = 0; i < 3; i++)
		asm("add %w0, %w0, w7" : "+r"(a) : "r"(i));
	return a;
}

int main(void)
{
	char text[] = "written by svc\n";
	fflush(stdout);
	long n = syscall3(64, 1, (long)text, sizeof text - 1);
	printf("%ld %d %d\n", n, syscall1(57, 1000) == -9, (int)syscall3(64, 1000, 0, 0));
	printf("%ld %d\n", odd(4, 38.5), places(10));
	return 0;
}
