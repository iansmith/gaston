#include <stdio.h>

/* The operand of & may be a string literal, whose address is that of an array,
   and *f where f points to a function, which gives f again. */

static int one(int x) { return x + 1; }
static int two(int x) { return x + 2; }
static const char (*table[])[4] = { &"abc", &"def" };

int main(void)
{
	char (*s)[6] = &"hello";
	int (*f)(int) = &*one;
	int (*g)(int) = two;
	int (**pg)(int) = &g;
	int a[3] = { 1, 2, 3 };
	int (*pa)[3] = &a;

	printf("%s %c %d\n", *s, (*s)[1], (int)sizeof *s);
	printf("%d %d\n", (int)sizeof *&"four", (int)sizeof *&L"wide");
	printf("%s %s\n", *table[0], *table[1]);
	printf("%d %d %d\n", f(1), (&*g)(1), (&**pg)(1));
	*&*pg = one;
	printf("%d %d %d\n", g(1), &*g == one, &*one == &one);
	printf("%d %d\n", (*pa)[2], &*pa == &a);
	return 0;
}
