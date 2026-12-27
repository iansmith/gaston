// goto to a label of an enclosing function: registers that calls preserve, the
// stack pointer and the variables are right behind it.
#include <stdio.h>
#include <stdlib.h>

static int simple(int n) {
	__label__ out;
	int r = 0;
	void f(int k) { r = k; if (k > n) goto out; f(k + 1); r = -1; }
	f(0);
	return -2;
out:
	return r;
}

static int through_qsort(int n) {
	__label__ found;
	int v[10] = { 5, 3, 9, 1, 7, 2, 8, 6, 4, 0 }, at = 0;
	int cmp(const void *a, const void *b) {
		if (*(const int *)a == n || *(const int *)b == n) { at = n; goto found; }
		return *(const int *)a - *(const int *)b;
	}
	register int kept = n * 3;
	qsort(v, 10, sizeof *v, cmp);
	return -1;
found:
	return at * 100 + kept;
}

static int levels(int n) {
	__label__ a, b, c;
	int count = 0, r = 0;
	void one(int k) {
		__label__ a;
		void two(int m) {
			count++;
			switch (m) {
			case 0: goto a;
			case 1: goto b;
			case 2: goto c;
			}
		}
		two(k);
		r = r * 10 + 9;
		return;
	a:
		r = r * 10 + 1;
	}
	one(n);
	one(n + 1);
	r = r * 10 + 8;
b:
	r = r * 10 + 2;
c:
	r = r * 10 + 3;
	return r * 10 + count;
}

// The arrays that are live at the label stay, the others go, whatever the
// number of times it is done.
static long arrays(int n) {
	long s = 0;
	int a[n];
	for (int i = 0; i < n; i++) a[i] = i;
	for (int i = 0; i < 20000; i++) {
		__label__ next;
		int b[n + i % 7];
		void g(void) { int c[500]; c[i % 500] = i; b[n - 1] += c[i % 500]; if (i % 3) goto next; s++; }
		b[n - 1] = 1;
		{
			int d[1000 + i % 5];
			d[999] = 1;
			g();
			s += d[999];
		}
	next:
		s += b[n - 1] + a[n - 1];
	}
	for (int i = 0; i < n; i++) s = s * 3 + a[i];
	return s;
}

static int repeated(void) {
	__label__ again;
	int tries = 0;
	void retry(void) { if (++tries < 1000) goto again; }
again:
	retry();
	return tries;
}

// Each activation has its own label.
static int nested_frames(int n, void (*up)(void)) {
	__label__ here;
	int seen = 0;
	void leave(void) { seen = n; goto here; }
	if (n == 0) { up(); return -1; }
	nested_frames(n - 1, n == 3 ? leave : up ? up : leave);
	return 1;
here:
	return seen * 100 + n;
}

static double floats(double x) {
	__label__ l;
	double a = x * 2, b = x * 3, c = x * 4;
	void f(void) { double p = a * b, q = b * c; if (p < q) goto l; a = q; }
	f();
	return 0;
l:
	return a + b + c;
}

static int cleaned;
static void clean(int *p) { cleaned += *p; }
static int cleanups(void) {
	__label__ l;
	void f(void) { int k __attribute__((cleanup(clean))) = 5; goto l; }
	{
		int j __attribute__((cleanup(clean))) = 100;
		f();
	}
l:
	return cleaned;
}

static int computed(int n) {
	__label__ x, y;
	void *t[] = { &&x, &&y };
	int r = 0;
	void f(void) { r++; goto y; }
	goto *t[n];
x:
	f();
	r += 100;
y:
	return r;
}

static int in_expression(int n) {
	int k = 1;
	int v = 10 + ({
		__label__ out;
		void f(int m) { if (m) goto out; k++; }
		f(n);
		k += 10;
	out:
		k;
	});
	return v * 100 + k;
}

int main(void) {
	printf("%d\n", simple(20));
	printf("%d\n", through_qsort(6));
	printf("%d %d %d\n", levels(0), levels(1), levels(2));
	printf("%ld\n", arrays(12));
	printf("%d\n", repeated());
	printf("%d %d\n", nested_frames(3, 0), nested_frames(2, 0));
	printf("%g\n", floats(1.5));
	printf("%d\n", cleanups());
	printf("%d %d\n", computed(0), computed(1));
	printf("%d %d\n", in_expression(0), in_expression(1));
	return 0;
}
