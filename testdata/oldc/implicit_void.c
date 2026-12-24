/* Before "void" was everywhere, a function that returns nothing was defined
   without a type, which means int. Declared with void first, such a
   definition keeps void in gcc, with a warning ("conflicting types"), and
   keeps the linkage of its declaration. */
#include <stdio.h>

static void show();
void twice();

static int n;

show(s)
char *s;
{
	printf("%s %d\n", s, ++n);
}

twice(x)
int x;
{
	n += 2 * x;
}

int main(void)
{
	void (*f)() = show;

	show("one");
	twice(3);
	f("two");
	return 0;
}
