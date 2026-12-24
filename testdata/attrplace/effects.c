/* Attributes that are for the type they stand behind, and attributes that
   make a statement: what they change shows when the program runs. */
#include <stdio.h>

#define A(n) __attribute__((aligned(n)))

/* Behind a "*" an alignment is the pointer type's. */
int *A(32) plain;
int *A(32) *to;
int *A(32) A(16) both;
int **A(64) *deep;
struct member { char c; int *A(16) p; char d; };
struct grouped { char c; int (A(16) m); char d; };
typedef int (A(32) wide);
/* In a type name, for the whole type. */
unsigned long named[] = {
	_Alignof(int A(16)), _Alignof(int *A(16)), _Alignof(int A(16) *), sizeof(struct { char c; int (A(8) x); }),
	__alignof__(plain), __alignof__(to), __alignof__(*to), __alignof__(both), __alignof__(deep), __alignof__(*deep),
	__alignof__(**deep), sizeof(struct member), __alignof__(struct member), sizeof(struct grouped), __alignof__(wide),
};

int calls;
void call(void) { calls++; }

/* The attribute is the statement of the "if": the call is the next one. */
int alone(int c)
{
	calls = 0;
	if (c)
		__attribute__((unused)) call();
	return calls;
}

int loop(int c)
{
	calls = 0;
	for (int i = 0; i < c; i++)
		__attribute__((unused)) call();
	return calls;
}

int falls(int c)
{
	calls = 0;
	switch (c) {
	case 1:
		call();
		__attribute__((fallthrough));
	case 2:
		if (calls)
			__attribute__((fallthrough));
		else
	case 3:
			call();
		call();
	}
	return calls;
}

/* It begins the declaration of an int. */
int declares(int c)
{
	c = 5;
	{
		__attribute__((unused)) c = 7;
	}
	return c;
}

/* What an old-style parameter is declared with is not the function's. */
int old(a, b, c)
	int a __attribute__((unused)), b;
	const __attribute__((unused)) char *c;
{
	return a - b;
}

int main(void)
{
	for (unsigned i = 0; i < sizeof named / sizeof *named; i++)
		printf("%lu ", named[i]);
	printf("\n%d %d, %d %d\n", alone(0), alone(1), loop(0), loop(3));
	printf("%d %d %d %d\n", falls(1), falls(2), falls(3), falls(4));
	printf("%d %d\n", declares(1), old(5, 3, ""));
	return 0;
}
