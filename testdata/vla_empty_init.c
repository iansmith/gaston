#include <stdio.h>
#include <string.h>

struct pair { int x; char c; };
struct big { long l[5]; };

static int calls;
static int count(int n) { calls++; return n; }

/* Leaves something on the stack that is not zero. */
static void dirty(void) {
	volatile char b[6000];
	memset((void *)b, 0x5a, sizeof b);
}

static int nonzero(const void *p, unsigned long n) {
	int bad = 0;
	for (unsigned long i = 0; i < n; i++)
		bad += ((const unsigned char *)p)[i] != 0;
	return bad;
}

static void sizes(int n) {
	char c[n] = {};
	short s[n] = {};
	int i[count(n)] = {}, after = nonzero(i, sizeof i);
	struct pair p[n] = {};
	struct big b[n] = {};
	void *q[n] = {};
	long double ld[n] = {};
	_Alignas(64) char wide[n] = {};
	printf("%d: %d %d %d %d %d %d %d %d, after %d, calls %d, aligned %d\n", n,
		nonzero(c, sizeof c), nonzero(s, sizeof s), nonzero(i, sizeof i), nonzero(p, sizeof p),
		nonzero(b, sizeof b), nonzero(q, sizeof q), nonzero(ld, sizeof ld), nonzero(wide, sizeof wide),
		after, calls, (int)((unsigned long)wide % 64));
}

static void dims(int n) {
	int a[2][n] = {}, b[n][3] = {}, c[n][2][n] = {};
	typedef int row[n];
	row d = {};
	const row e = {};
	row f[2] = {};
	int g[n];
	__typeof__(g) h = {};
	printf("dims %d %d %d %d %d %d %d\n", nonzero(a, sizeof a), nonzero(b, sizeof b), nonzero(c, sizeof c),
		nonzero(d, sizeof d), nonzero(e, sizeof e), nonzero(f, sizeof f), nonzero(h, sizeof h));
}

/* The neighbours of an array keep their values. */
static void neighbours(int n) {
	char before[n];
	memset(before, 1, sizeof before);
	char a[n] = {};
	char after[n];
	memset(after, 2, sizeof after);
	int ok = 1;
	for (int i = 0; i < n; i++)
		ok &= before[i] == 1 && a[i] == 0 && after[i] == 2;
	printf("neighbours %d\n", ok);
}

/* It is cleared each time the declaration is reached, and not if a jump
   goes around it. */
static void again(int n) {
	int sum = 0;
	for (int i = 1; i <= n; i++) {
		int a[i] = {};
		for (int j = 0; j < i; j++)
			sum += a[j]++;
		sum += a[i - 1];
	}
	for (int a[n] = {}; a[0] < 3; a[0]++)
		sum += a[0] * 10 + a[n - 1];
	switch (n) {
		int k;
	case 7:
		k = 5;
		{
			int a[n] = {};
			sum += a[6] + k;
		}
	}
	printf("again %d\n", sum);
}

int main(void) {
	for (int n = 1; n < 40; n += 1 + n / 3) {
		dirty();
		sizes(n);
	}
	dirty();
	dims(5);
	dirty();
	neighbours(13);
	dirty();
	again(7);
	return 0;
}
