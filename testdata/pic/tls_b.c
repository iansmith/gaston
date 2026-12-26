__thread int two = 2;
__thread char last = 'z';
extern __thread int one;
int other(int a, int *p)
{
	*p += a;
	last++;
	return a + one;
}
