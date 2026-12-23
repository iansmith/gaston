int f(int x)
{
	__asm__ ("" : : "r"(no_such_variable));
	return x;
}
