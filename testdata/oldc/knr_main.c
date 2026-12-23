/* main with an identifier list. */
#include <stdio.h>

int main(argc, argv) int argc; char **argv;
{
	printf("%d %d\n", argc, argv[argc] == 0);
	return argc + 41;
}
