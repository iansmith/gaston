/* "$" in names and in what the preprocessor makes of them, and the characters
   of universal character names in the literals of C90. */
#include <stdio.h>

#define STR(x) #x
#define CAT(a, b) a##b
#define V$ 4

static int a$b = 1, $ = 2, CAT(x$, y) = 3;

int main(void)
{
	printf("%d %d %d %d\n", a$b, $, x$y, V$);
	puts(STR(a$b 1$2 $));
	puts("caf\u00e9 \U0001f600 " STR(\u00e9));
	return 0;
}
