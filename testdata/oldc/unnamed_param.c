/* A function that must have the type of the others in a table and does not
   use a parameter leaves its name out: C++ and C2X allow it, and GNU C did
   before ("ISO C does not support omitting parameter names in function
   definitions before C2X" with -pedantic). The constants "2.0i" and "3j" are
   GNU C's imaginary ones. */
#include <stdio.h>

typedef int op(int, int);

static int first(int a, int) { return a; }
static int second(int, int b) { return b; }
static int neither(int, int) { return -1; }
static int both(int a, int b) { return a + b; }
static int count(const char *, void *, int (*)(int), ...) { return 4; }

int main(void)
{
	static op *const ops[] = { first, second, neither, both };
	double _Complex z = 1.5 + 2.0i;
	int _Complex n = 4 + 3j;
	int i;

	for (i = 0; i < 4; i++)
		printf("%d ", ops[i](10, 20));
	printf("%d\n", count("", 0, 0, 1, 2));
	printf("%g %g %d %d\n", __real__ z, __imag__ z, __real__ n, __imag__ n);
	return 0;
}
