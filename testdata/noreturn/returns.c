/* A function that is declared not to return and returns all the same: the
 * behavior is undefined, and with gcc -O0 the program goes on with the code
 * that follows the call in the object file, because gcc compiles no jump and
 * no return that nothing reaches. gaston compiles none either, so the same
 * happens: after the arm of an if statement comes the other arm, after the
 * body of a loop what follows the loop, and after the last statement of a
 * function the next function. returns.want is the output of gcc's program. */
#include <stdio.h>
#include <stdlib.h>

__attribute__((noreturn)) void back(int);
_Noreturn void here(int n);

static int done;

void arm(int x)
{
	printf("arm %d\n", x);
	if (x)
		back(1);
	printf("after the if statement\n");
}

int other_arm(int x)
{
	printf("other arm %d\n", x);
	if (x > 1) {
		back(2);
	} else {
		printf("the other arm\n");
	}
	return 7;
}

void loops(void)
{
	for (int i = 0; i < 3; i++) {
		printf("for %d\n", i);
		here(i);
	}
	printf("after the for statement\n");
	while (done < 3) {
		printf("while %d\n", done++);
		here(3);
	}
	printf("after the while statement\n");
}

int main(void)
{
	arm(0);
	arm(1);
	printf("returned %d\n", other_arm(1));
	printf("returned %d\n", other_arm(2));
	loops();
	printf("the end of main\n");
	fflush(stdout);
	back(3);
}

void next(void)
{
	printf("the next function\n");
	fflush(stdout);
	_Exit(0);
}

void here(int n) { printf("here(%d) returns\n", n); }
