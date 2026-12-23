/* Compiled by gcc: a page with unmapped pages on both sides. */
static long sys(long n, long a, long b, long c, long d, long e, long f)
{
	register long x8 asm("x8") = n, x0 asm("x0") = a, x1 asm("x1") = b, x2 asm("x2") = c;
	register long x3 asm("x3") = d, x4 asm("x4") = e, x5 asm("x5") = f;
	asm volatile("svc 0" : "+r"(x0) : "r"(x8), "r"(x1), "r"(x2), "r"(x3), "r"(x4), "r"(x5) : "memory");
	return x0;
}
#define PAGE 65536
char *guarded(long *size)
{
	char *p = (char *)sys(222 /* mmap */, 0, 3 * PAGE, 0 /* PROT_NONE */, 0x22 /* private, anonymous */, -1, 0);
	if ((unsigned long)p > -4096ul || sys(226 /* mprotect */, (long)p + PAGE, PAGE, 3, 0, 0, 0) != 0)
		return 0;
	*size = PAGE;
	return p + PAGE;
}
