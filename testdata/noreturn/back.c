/* See returns.c: it declares this function with the attribute noreturn. */
#include <stdio.h>

void back(int n)
{
	printf("back(%d) returns\n", n);
	fflush(stdout);
}
