int f(int x, int *p)
{
	int y;
	__asm__ ("" : "=r"(y) : "1"(x));
	__asm__ __volatile__ ("" : "+r"(x), "=&r"(y));
	__asm__ ("" : "+r"(x + 1));
	__asm__ ("" : : "=r"(x));
	__asm__ ("" : "=r"(y) : "[z]"(x));
	__asm__ ("" : "+r"(y) : "0"(x));
	__asm__ ("" : "=r"(y) : "0"(x), "0"(1));
	__asm__ goto ("" : : : : out);
out:
	return x;
}
