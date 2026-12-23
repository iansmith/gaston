int f(int p)
{
	int a = 1;
	int a = 2;
	{ int inner = 3; a = inner; }
	return a + inner + p;
}
