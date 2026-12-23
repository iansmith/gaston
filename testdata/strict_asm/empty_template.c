__asm__ ("");
int f(int x, int *p)
{
	__asm__ ("" : "+r"(x) : : "memory");
	__asm__ __volatile__ ("");
	asm ("" "" : : : "memory", "cc");
	__asm__ ("" : [out] "+r"(x), "+m"(p[1]) : "r"(p), "m"(*p));
	if (x) __asm__ ("" : : "r"(x)); else __asm__ ("");
	return x;
}
