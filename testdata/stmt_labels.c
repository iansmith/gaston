/* Labeled statements and switch (C11 6.8.1, 6.8.4.2), and comma expressions in
 * every controlling position. */
#include <stdio.h>

enum { FIVE = 5 };
static int calls;
static int count(int v) { calls++; return v; }

/* case labels inside a loop inside the switch */
static int duff(char *to, const char *from, int n)
{
	int laps = (n + 3) / 4;
	switch (n % 4) {
	case 0: do { *to++ = *from++;
	case 3:      *to++ = *from++;
	case 2:      *to++ = *from++;
	case 1:      *to++ = *from++;
		} while (--laps > 0);
	}
	*to = 0;
	return n;
}

static int classify(int c)
{
	int r = 0;
	switch (c) {
	case 'a': case 'b':
	case FIVE: r = 1; break;
	case FIVE + 1 ? 100 : 200: r = 2; break;
	case sizeof(int) * 2: r = 3;	/* falls through */
	case -1: r += 10; break;
	default: r = 9; break;
	case 1 << 4 | 1: r = 4;
	}
	return r;
}

static int nested(int a, int b)
{
	switch (a) {
	case 1:
		switch (b) {
		case 1: return 11;
		default: return 19;
		}
	case 2:
		if (b) {
		case 3:
			return 30 + b;
		}
		return 20;
	}
	return 0;
}

/* a body that is not a block, and one without a matching label */
static int single(int a) { int r = 0; switch (a) case 4: r = 44; return r; }
static int nothing(int a) { switch (a) { a = 5; } switch (a) { case 77: a = 0; } switch (a); return a; }

static int decls(int a)
{
	switch (a) {
		int t;
	case 0:;
		int u = 3;
		t = u + 1;
		return t;
	case 1: t = 8; { int t = 9; a = t; } return a * 10 + t;
	default: ;
	}
	return -1;
}

static int gotos(int n)
{
	int total = 0;
	goto test;
again:
	total += n--;
test:
	if (n > 0) goto again;
	if (total > 100) goto out;
	for (;;) {
		for (;;) goto inner_done;
	inner_done:
		total++;
		break;
	}
	goto out;
out: last: return total;
}

/* continue inside a switch belongs to the loop, break to the switch */
static int loop_switch(void)
{
	int i, s = 0;
	for (i = 0; i < 6; i++) {
		switch (i) {
		case 1: continue;
		case 2: break;
		case 4: s += 100; continue;
		default: s += 10;
		}
		s++;
	}
	return s;
}

int main(void)
{
	char buf[16];
	int i, j, k;

	for (i = 1; i <= 9; i++) { duff(buf, "abcdefghij", i); printf("%s ", buf); }
	printf("\n");
	printf("%d %d %d %d ", classify('a'), classify('b'), classify(5), classify(100));
	printf("%d %d %d %d\n", classify(8), classify(-1), classify(17), classify(1234));
	printf("%d %d %d %d %d ", nested(1, 1), nested(1, 2), nested(2, 0), nested(2, 5), nested(3, 7));
	printf("%d\n", nested(9, 9));
	printf("%d %d %d\n", single(4), single(5), nothing(6));
	printf("%d %d %d\n", decls(0), decls(1), decls(2));
	printf("%d %d\n", gotos(4), gotos(20));
	printf("%d\n", loop_switch());

	for (i = 0, j = 10, k = 1; count(1), i < j; i++, j -= 2, k *= 2) ;
	printf("%d %d %d %d\n", i, j, k, calls);
	for (int a = 0, b = 5; a < b; a++, b--) k += a, k += b;
	printf("%d\n", k);
	i = 0;
	while (count(0), i < 3) i++, j++;
	do i--; while (count(0), i > 0);
	if (i = 7, i == 7) printf("if %d %d\n", i, j);
	switch (i++, i) { case 8: printf("eight\n"); }
	for (;;) { if (i++ > 10) break; }
	printf("%d %d\n", i, calls);
	{ goto end; end: }
	return i = 3, 0;
}
