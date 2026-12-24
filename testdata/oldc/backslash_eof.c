/* A file that ends in a backslash and a newline: the line has nothing to be
 * joined to. gcc warns and takes the line as it is. */
#include <stdio.h>

#define SUM 1 + \
	2

int main(void)
{
	printf("%d\n", SUM);
	return 0;
}

#define LAST 3 \
