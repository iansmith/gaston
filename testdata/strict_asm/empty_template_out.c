int f(int x, int *p)
{
	int y;
	__asm__ ("" : "=r"(y) : "0"(x));
	__asm__ __volatile__ ("" : "+r"(x), "=&r"(y));
	__asm__ ("" : "+r"(x + 1));
	__asm__ ("" : : "=r"(x));
	return x;
}
