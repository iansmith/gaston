/* A variable length array may have an empty initializer: all of it is zero. */
#include <stdio.h>
#include <string.h>

struct s { char c; double d; char t[3]; };

__attribute__((noinline)) static void dirty(void) {
	volatile char junk[3000];
	for (int i = 0; i < 3000; i++)
		junk[i] = 0x5a;
}

static int nonzero(const void *p, size_t n) {
	int bad = 0;
	for (size_t i = 0; i < n; i++)
		bad += ((const unsigned char *)p)[i] != 0;
	return bad;
}

__attribute__((noinline)) static int chars(int n) {
	int before = 0x1234567;
	char v[n] = {};
	int after = 0x7654321;
	int r = nonzero(v, sizeof v);
	memset(v, 1, sizeof v);
	return r + (before != 0x1234567) + (after != 0x7654321);
}

__attribute__((noinline)) static int many(int n, int m) {
	int a[n][3] = {}, b[3][m] = {};
	struct s c[n] = {};
	const long d[n + m] = {};
	_Alignas(64) short e[m] = {};
	int *p[n] = {};
	return nonzero(a, sizeof a) + nonzero(b, sizeof b) + nonzero(d, sizeof d) + nonzero(e, sizeof e) +
		(p[n - 1] != 0) + (c[n - 1].d != 0) + c[n - 1].t[2] + ((unsigned long)e % 64 != 0);
}

/* The array is cleared each time its declaration is reached. */
__attribute__((noinline)) static int again(int n) {
	int bad = 0;
	for (int i = 1; i < n; i++) {
		int v[i] = {};
		bad += nonzero(v, sizeof v);
		memset(v, -1, sizeof v);
	}
	int i = 0;
back:;
	int w[5 + i] = {};
	bad += nonzero(w, sizeof w);
	w[4] = 1;
	if (i++ < 3)
		goto back;
	return bad;
}

int main(void) {
	int bad = 0;
	for (int n = 1; n < 70; n++) {
		dirty();
		bad += chars(n);
		dirty();
		bad += many(n, 70 - n);
	}
	printf("%d ", bad);
	dirty();
	printf("%d\n", again(40));
	return bad;
}
