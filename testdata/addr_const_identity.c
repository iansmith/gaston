// What gcc folds of an address that an integer holds: the operations that
// leave their operand as it is, those whose other operand decides alone, and
// the comparison of an address inside an object with a null pointer.
#include <stdio.h>

int g, h[4];
double _Complex z;
struct s { int a, b; } sv;

long a1 = (long)&g * 1, a2 = 1 * (long)&g, a3 = (long)&g | 0, a4 = (long)&g ^ 0, a5 = (long)&g & -1;
long a6 = (long)&g / 1, a7 = (long)&g << 0, a8 = (long)&g >> 0, a9 = +(long)&g, a10 = 0 | (long)&g;
long z1 = (long)&g * 0, z2 = 0 * (long)&g, z3 = (long)&g & 0, z4 = (long)&g % 1, z5 = 0 / (long)&g, z6 = 0 << (long)&g;
long m1 = (long)&g | -1, m2 = -1 | (long)&g;
int *p1 = (int *)((long)&g * 1), *p2 = (int *)((long)&h[1] | 0);
long c1 = (long)&h[2] * 1 + 4, c2 = (long)&g / 1 * 1, c3 = (long)&g + 0 * (long)&h;
unsigned long u1 = (unsigned long)&g * 1u;
int n1 = &__real__ z == 0, n2 = &__imag__ z != 0, n3 = &sv.b == 0, n4 = &h[1] != 0, n5 = 0 == &sv.b;
int n6 = (void *)0 != &h[2], n7 = "abc" + 1 == 0, n8 = (long)&h[1] == 0, n9 = (long)&g + 4 == 4, n10 = ((long)&g | 0) == 0;

int main(void) {
	static long s1 = (long)&sv.b * 1;
	long x = (long)&g;
	printf("%d %d %d %d %d %d %d %d %d %d\n", a1 == x, a2 == x, a3 == x, a4 == x, a5 == x, a6 == x, a7 == x, a8 == x, a9 == x, a10 == x);
	printf("%ld %ld %ld %ld %ld %ld %ld %ld\n", z1, z2, z3, z4, z5, z6, m1, m2);
	printf("%d %d %d %d %d %d %d\n", p1 == &g, p2 == &h[1], c1 == (long)&h[3], c2 == x, c3 == x, u1 == (unsigned long)x, s1 == (long)&sv.b);
	printf("%d %d %d %d %d %d %d %d %d %d\n", n1, n2, n3, n4, n5, n6, n7, n8, n9, n10);
	return 0;
}
