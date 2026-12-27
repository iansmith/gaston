// Nested functions that return, take and pass on structures of run-time size.
int printf(const char *, ...);
static int sum(int n, int seed) {
	typedef struct { char v[n]; int k; } B;
	B a, b;
	int calls = 0;
	B make(int x) { B t; calls++; for (int i = 0; i < n; i++) t.v[i] = x + i; t.k = x * 100; return t; }
	B pass(B in, int d, B two) { in.k += d + two.k; in.v[0]++; return in; }
	B deref(B *p) { return *p; }
	B deep(int d) { if (d == 0) return make(seed); B q = {}; q = deep(d - 1); q.k++; return q; }
	B se(int x) { return ({ B z; z = make(x); z.k--; z; }); }
	B many(int a1, int a2, int a3, int a4, int a5, int a6, int a7, int a8, int a9, B l) { l.k = a1 + a9; return l; }
	a = make(seed);
	{ B m = {}; m = make(3); b = pass(a, 7, m); }
	make(9); (void)make(10);
	int r = b.k + a.k + b.v[0] + deref(&a).k + make(4).v[n - 1] + deep(3).k + se(5).k;
	B (*fp)(int) = make;
	b = fp(6); r += b.k + (*fp)(7).k + fp(8).v[0];
	{ B m = {}; m = make(1); m = pass(m, 1, b); a = b = pass(m, 2, a); }
	r += a.k + many(1,2,3,4,5,6,7,8,9, b).k;
	for (int i = 0; i < 100000; i++) { a = make(i); if (make(i).k != i * 100) return -1; }
	a = (make(1), make(2)); r += a.k;
	int s = sizeof(make(1));
	return r + calls + s + (int)sizeof a;
}
int main(void) {
	for (int n = 1; n < 40; n += 3) printf("%d %d\n", n, sum(n, n * 5));
	return 0;
}
