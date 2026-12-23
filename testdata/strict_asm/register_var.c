long f(long n)
{
	register long x8 __asm__("x8") = n;
	register long x0 __asm__("x0");
	return x8;
}
