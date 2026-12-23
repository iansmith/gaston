int f(int x)
{
	__asm__ ("" : "+r"(x) : : "memory");
	return x;
}
