#include <stdio.h>

static int calls;
static int count(int n) { calls++; return n; }

/* The bound of a parameter's array type with a variable length array type in it. */
static int sized(int n, int (*a)[sizeof(char[count(n)])]) { n = 0; return a[1][1] + (int)sizeof *a; }
static int twice(int n, int (*a)[sizeof(char[n]) / 2], int (*b)[sizeof(char[n][2])]) { n = 0; return (int)sizeof *a * 100 + (int)sizeof *b; }
static int decays(int n, char b[sizeof(int[count(n)])]) { return b[1]; }
static int cast(int n, int *v, int (*a)[(*(int (*)[count(n)])v)[1]]) { return (int)sizeof *a + a[1][0]; }
static int both(int n, int (*a)[n], int (*b)[sizeof *a / sizeof(int[n]) + sizeof(char[n])]) { return (int)sizeof *b + a[0][0]; }
static int recurse(int n, int (*a)[sizeof(char[n])]) {
	int inner = n > 1 ? recurse(n - 1, (int (*)[n - 1])a) : 0;
	return inner * 10 + (int)sizeof *a / 4;
}
static int old(n, a) int n; int (*a)[sizeof(char[n])]; { return a[1][0] + (int)sizeof *a; }

int proto(int n, int (*a)[sizeof(char[n])]);
int again(int n, int (*a)[sizeof(char[n])]), proto(int n, int (*a)[sizeof(char[n])]);

int main(void) {
	int m[2][3] = {{1, 2, 3}, {4, 5, 6}};
	printf("sized %d, calls %d\n", sized(3, m), calls);
	printf("twice %d\n", twice(6, m, 0));
	printf("decays %d, calls %d\n", decays(3, "ab"), calls);
	printf("cast %d, calls %d\n", cast(3, m[0], (int (*)[2])m), calls);
	printf("both %d\n", both(3, m, 0));
	printf("recurse %d\n", recurse(3, m));
	printf("old %d\n", old(3, m));
	{
		int proto(int n, int (*a)[sizeof(char[n])]);
		int (*p)(int n, int (*a)[sizeof(char[n])]) = proto;
		printf("proto %d %d\n", proto(3, m), p(3, m));
	}
	return 0;
}

int proto(int n, int (*a)[sizeof(char[n])]) { return a[1][2] * 10 + (int)sizeof *a; }
