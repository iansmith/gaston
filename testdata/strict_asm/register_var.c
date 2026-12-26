long f(long n)
{
	register long x8 __asm__("x8") = n;
	register long x0 __asm__("x0");
	return x8;
}

void g(void)
{
	register int y __asm__("x32");
	register long sp __asm__("sp");
	register struct { long a, b, c; } s __asm__("x1");
}
