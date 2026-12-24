/* The main of a hosted program with its third parameter, which gcc takes for
   one of the forms that main has, and the name main where it is not the
   function of the program: none of this is what -Wmain is about. */
#include <stdio.h>
#include <string.h>

struct entry { int main; };

static int twice(int main) { return 2 * main; }

static int count(char **list)
{
	int main = 0;
	while (list[main])
		main++;
	return main;
}

int main(int argc, char *argv[], char *envp[])
{
	struct entry e = { 20 };
	int (*self)(int, char **, char **) = main;

	printf("%d %d\n", twice(e.main) + argc, count(argv));
	printf("%d %d\n", self == main, envp != 0 && count(envp) >= 0);
	return strlen(argv[0]) == 0;
}
