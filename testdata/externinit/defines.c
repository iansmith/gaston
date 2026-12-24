// A file-scope declaration with extern and an initializer is a definition.
#include <stdio.h>

extern int plain = 3;
extern int arr[] = {1, 2, 3};
extern const char *const names[] = {"one", "two"};
extern struct pt { int x, y; } origin = {4, 5};

extern int declared;
extern int declared = 7; // after a declaration
int declared;            // and before a tentative definition

static int internal;
extern int internal; // keeps the internal linkage
extern int internal = 11;

extern double later;
double use_later(void) { return later; }
extern double later = 2.5;

int main(void) {
	printf("%d %d %d %d\n", plain, arr[0] + arr[1] + arr[2], (int)(sizeof arr / sizeof arr[0]), declared);
	printf("%s %s %d %d\n", names[0], names[1], origin.x, origin.y);
	printf("%d %g\n", internal, use_later());
	return 0;
}
