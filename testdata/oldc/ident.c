/* #ident and #sccs put a version string into the object file for what(1)
 * and ident(1) to find. They are no part of C; gcc takes them. */
#include <stdio.h>

#ident "@(#)ident.c 1.4 88/02/08"
#sccs "@(#)ident.c 1.4"

#define VERSION "ident.c 1.4"
#ident VERSION

int main(void)
{
#ident "inside a function too"
	printf("%s\n", VERSION);
	return 0;
}
