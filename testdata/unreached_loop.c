/* The parts of a loop that nothing reaches are not compiled, as under gcc
 * -O0, which builds the flow graph first: the third expression of a for
 * statement and the condition of a do statement, where the body neither ends
 * nor continues, and the condition of a loop that is itself not reached.
 * undef() has no definition, and both compilers link this file.
 * unreached_loop.want is the output of gcc's program. */
#include <stdio.h>

int undef(int);

static int count(int v) { printf(" c%d", v); return v; }

/* The third expression: the body returns, breaks or jumps away. */
static int third(int x)
{
	switch (x) {
	case 0:
		for (;; undef(0)) { return 10; }
	case 1:
		for (; x; undef(1)) { if (x > 5) break; return 11; }
		return -1;
	case 2:
		for (; x; undef(2)) { goto out; }
		return -2;
	case 3:
		for (count(x); count(x + 1); undef(3)) { break; }
		return 13;
	case 4:
		for (int i = 0; i < 3; undef(4)) return 14 + i;
		return -4;
	case 5:
		for (; x < 9; undef(5)) { while (1) { if (x) return 15; } }
		return -5;
	case 6:
		for (; x < 9; undef(6)) { switch (x) { default: return 16; } }
		return -6;
	}
out:
	return 12;
}

/* It is reached: the body ends, or continues. */
static int third_reached(int x)
{
	int n = 0;

	switch (x) {
	case 0:
		for (; n < 3; n += count(1)) { if (n == 1) continue; return 20 + n; }
		return 30 + n;
	case 1:
		for (; n < 3; n += count(1)) { if (n < 2) continue; return 20 + n; }
		return -1;
	case 2:
		for (; n < 3; n += count(1)) { if (n == 1) break; }
		return 40 + n;
	case 3:
		for (; n < 3; n += count(1)) { switch (n) { case 0: break; default: return 50 + n; } }
		return -3;
	}
	return 0;
}

/* The condition of a do statement. */
static int until(int x)
{
	int n = 0;

	switch (x) {
	case 0:
		do { return 60; } while (undef(10));
	case 1:
		do { if (n) break; return 61; } while (undef(11));
		return -1;
	case 2:
		do { goto out; } while (undef(12));
	case 3:
		do { if (n++ < 2) continue; return 63; } while (count(n));
		return -3;
	case 4:
		do { n++; } while (count(n) < 3);
		return 64;
	}
out:
	return 62;
}

/* A loop that nothing reaches, with a condition that is evaluated although
 * its value is known. */
static int unreached(int x)
{
	if (x == 1) goto second;
	if (x == 2) goto third;
	return 70;
	while (undef(20) && 0) x++;
second:
	x += 100;
	return x;
	for (undef(21); undef(22) && 0; undef(23)) x++;
third:
	x += 200;
	return x;
	do x++; while (undef(24) && 0);
}

/* A loop that a label in the body leads into: the label leads to a return. */
static int entered(int x)
{
	if (x == 1) goto in;
	if (x == 2) goto in2;
	if (x == 3) goto in3;
	return 80;
	for (undef(30); x; undef(31)) { undef(32); in: return 81; }
	for (; 0; undef(33)) { if (x) { in2: return 82; } }
	do { undef(34); in3: return 83; } while (undef(35));
}

int main(void)
{
	for (int x = 0; x < 7; x++)
		printf(" %d", third(x));
	printf("\n");
	for (int x = 0; x < 4; x++)
		printf(" %d", third_reached(x));
	printf("\n");
	for (int x = 0; x < 5; x++)
		printf(" %d", until(x));
	printf("\n");
	for (int x = 0; x < 3; x++)
		printf(" %d", unreached(x));
	printf("\n");
	for (int x = 0; x < 4; x++)
		printf(" %d", entered(x));
	printf("\n");
	return 0;
}
