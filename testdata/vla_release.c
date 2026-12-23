/* The storage of a variable length array is released when its scope is left, by
 * any way out. Each loop would overflow the stack otherwise: ROUNDS times 1 KB
 * is far more than its size. */
#include <stdio.h>
#include <alloca.h>

#define ROUNDS 100000

static long fill(char *a, int n, int v)
{
	a[0] = v & 63;
	a[n - 1] = 1;
	return a[0] + a[n - 1];
}

static long block_end(int n)
{
	long s = 0;
	int i;
	for (i = 0; i < ROUNDS; i++) {
		char a[n + i % 7];
		s += fill(a, n, i);
	}
	return s;
}

static long by_continue(int n)
{
	long s = 0;
	int i = 0;
	while (i++ < ROUNDS) {
		char a[n];
		s += fill(a, n, i);
		if (i & 1) {
			char b[n + 1];
			s += fill(b, n + 1, i);
			if (i & 2)
				continue;
			s++;
		}
		switch (i & 3) {
		case 0: {
			char c[n];
			s += fill(c, n, 2);
			continue;
		}
		case 1:
			break;
		}
		s++;
	}
	return s;
}

static long by_break(int n)
{
	long s = 0;
	int i, j;
	for (i = 0; i < ROUNDS; i++) {
		for (j = 0;; j++) {
			char a[n];
			s += fill(a, n, j);
			if (j == 1)
				break;
		}
		switch (i % 3) {
		case 1: {
			char b[n];
			s += fill(b, n, 5);
			break;
		}
		default:
			s++;
		}
		do {
			char c[n];
			s += fill(c, n, 3);
			if (i & 1)
				break;
		} while (0);
	}
	return s;
}

static long goto_back(int n)
{
	long s = 0;
	int i = 0;
	char keep[n];
	fill(keep, n, 9);
again:;
	char a[n + 1];
	s += fill(a, n + 1, i);
inner:;
	char b[n + 2];
	s += fill(b, n + 2, i);
	if (++i < ROUNDS) {
		if (i % 3)
			goto inner;
		goto again;
	}
	return s * 100 + keep[0] + keep[n - 1];
}

static long goto_out(int n)
{
	long s = 0;
	int i;
	for (i = 0; i < ROUNDS; i++) {
		char a[n];
		s += fill(a, n, 1);
		{
			char b[n];
			s += fill(b, n, i);
			if (i & 1)
				goto next;
			if (i & 2)
				goto same;
		}
		s += 3;
	same:
		s += a[0];
	next:
		s += a[n - 1];
	}
	return s;
}

static long for_init(int n)
{
	long s = 0;
	int i;
	for (i = 0; i < ROUNDS; i++) {
		int k = 0;
		for (char a[n], *p = a; k < 3; k++) {
			char b[n];
			if (k == 0)
				fill(a, n, 4);
			if (k == 1)
				continue;
			s += p[0] + a[n - 1] + fill(b, n, k);
			if (i % 5 == 4)
				break;
		}
	}
	return s;
}

struct pair { long a, b, c; };

static long statement_expression(int n)
{
	long s = 0;
	int i;
	for (i = 0; i < ROUNDS; i++) {
		struct pair p = ({ struct pair v[n / 8]; v[1].a = i; v[1].b = 2; v[1].c = 3; v[1]; });
		s += p.a + p.b + p.c + ({ char v[n]; fill(v, n, 7); });
	}
	return s;
}

static long outer_survives(int n)
{
	int a[n], i, j;
	long s = 0;
	for (i = 0; i < n; i++)
		a[i] = i;
	for (i = 0; i < ROUNDS; i++) {
		int b[n];
		for (j = 0; j < 4; j++) {
			int c[n];
			b[j] = c[j] = -1;
			s += b[j] + c[j];
		}
	}
	for (i = 0; i < n; i++)
		s += a[i];
	return s;
}

/* alloca without a variable length array lasts until the function returns */
static long keeps_alloca(int n)
{
	char *p[20];
	long s = 0;
	int i;
	for (i = 0; i < 20; i++) {
		p[i] = alloca(n);
		p[i][0] = i;
		p[i][n - 1] = 1;
	}
	for (i = 0; i < 3; i++) {
		char a[n];
		s += fill(a, n, 40);
	}
	for (i = 0; i < 20; i++)
		s += p[i][0] + p[i][n - 1];
	return s;
}

static long same_address(int n)
{
	char *first = 0;
	int i, same = 0;
	for (i = 0; i < 10; i++) {
		char a[n];
		if (!first)
			first = a;
		same += a == first;
	}
	return same;
}

int main(void)
{
	printf("%ld\n", block_end(1000));
	printf("%ld\n", by_continue(1000));
	printf("%ld\n", by_break(1000));
	printf("%ld\n", goto_back(1000));
	printf("%ld\n", goto_out(1000));
	printf("%ld\n", for_init(1000));
	printf("%ld\n", statement_expression(1000));
	printf("%ld\n", outer_survives(1000));
	printf("%ld\n", keeps_alloca(1000));
	printf("%ld\n", same_address(1000));
	return 0;
}
