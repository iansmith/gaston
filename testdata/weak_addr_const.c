// The address of a weak symbol that nothing defines is null, so whether it
// is null is no constant: gcc refuses "int n = &w == 0;" at file scope, and
// what remains constant is here, with what the same tests give at run time.
#include <stdio.h>

extern int w __attribute__((weak)); // defined nowhere
void wf(void) __attribute__((weak));
int wd __attribute__((weak)) = 1; // weak, and defined here: not null
void wfd(void) __attribute__((weak));
void wfd(void) {}
int g;

// First, because gcc 13 takes "_Bool b = &x;" for a constant only before
// another initializer has tested the address of x.
_Bool b1 = &wd, b2 = wfd;
int c1 = &wd == 0, c2 = wfd == 0, c3 = !&wd;
int c4 = &w == &g, c5 = &w == &w, c6 = &w != &w;
long c7 = &w - &w;
int *p = &w;
void (*fp)(void) = wf;
long a = (long)&w + 4;
int c8 = &w || 1, c9 = &w && 0, c10 = 1 || &w, c11 = 0 && &w, c12 = 1 ? 2 : &w == 0;

int main(void) {
	static int s1 = &wd != 0;
	int r1 = &w == 0, r2 = wf == 0, r3 = !&w, r4 = &w ? 1 : 2;
	_Bool r5 = &w, r6 = wf;
	printf("%d %d %d %d %d %d %d %d %ld %d\n", c1, c2, c3, b1, b2, c4, c5, c6, c7, s1);
	printf("%d %d %d %d %d\n", c8, c9, c10, c11, c12);
	printf("%d %d %d %d %d %d %d %d %ld\n", r1, r2, r3, r4, r5, r6, p == 0, fp == 0, a);
	if (wf)
		wf();
	return 0;
}
