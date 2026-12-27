// Every kind of variable of an enclosing function, read and written by nested
// ones: what one side stores the other sees.
#include <stdarg.h>
#include <stdio.h>
#include <string.h>

struct small { int a, b; };
struct big { long v[9]; char c; };
union u { double d; long l; };
enum outside { A = 3 };

static int params(int i, char c, float f, double d, struct small s, struct big b, long double ld, __int128 w,
	int s1, int s2, int s3, int s4, char onstack, short sh, struct big *p, int arr[2]) {
	void change(void) {
		i++; c++; f *= 2; d /= 2; s.a += 10; b.v[8]--; b.c = 'z'; ld += 0.5L; w <<= 65; s4 -= 4; onstack ^= 1; sh = -sh;
		p->v[0] = 77; arr[1] = 5; p = &b;
	}
	change();
	printf("%d %c %g %g %d %d %ld %c %g %lx %d %d %d %ld %d\n", i, c, f, d, s.a, s.b, b.v[8], b.c, (double)ld,
		(long)(w >> 64), s4, onstack, sh, p->v[8], arr[1]);
	return s1 + s2 + s3;
}

static struct big result(int n) {
	struct big r = { { n } };
	struct big inner(int k) { struct big q = r; q.v[1] = k; r.v[2] += k; return q; }
	struct big t = inner(4); // at once into r gcc -O2 leaves what inner stores in it
	r = t;
	inner(5);
	r.v[3] = inner(6).v[2];
	return r;
}

static long registers(register int a) {
	register long r = 5;
	register int i;
	void bump(void) { r += a; a++; i += 2; }
	for (i = 0; i < 10; i++) bump();
	return r * 1000 + a;
}

static int sum(int n, ...) {
	va_list ap;
	int total = 0;
	int next(void) { return va_arg(ap, int); }
	double fnext(void) { return va_arg(ap, double); }
	va_start(ap, n);
	for (int i = 0; i < n; i++) total += next() + (int)fnext();
	va_end(ap);
	return total;
}

static int arrays(int n) {
	int a[n], m[n][n + 1];
	typedef int row[n + 1];
	int (*pm)[n + 1] = m;
	void fill(void) {
		for (int i = 0; i < n; i++) { a[i] = i; for (int j = 0; j <= n; j++) m[i][j] = i * j; }
	}
	int at(int i, int j) { row *q = pm; return q[i][j] + (int)(sizeof m / sizeof(row)) + (int)sizeof a; }
	int width(int k, int x[k][n]) { return sizeof x[0] / sizeof x[0][0] + k; }
	fill();
	int s = at(n - 1, n) + width(3, 0);
	for (int i = 0; i < 3; i++) {
		int b[i + 1];
		int last(void) { return b[i] + sizeof b; }
		b[i] = i * 7;
		s += last();
	}
	return s;
}

static void types(void) {
	enum inside { B = 9, C };
	struct s { enum inside e; int k; } v = { C, 1 };
	typedef struct s T;
	union u x = { .d = 1.0 };
	_Complex double z = 1.0 + 2.0i;
	_Bool flag = 0;
	struct { unsigned lo : 5, hi : 11; } bits = { 31, 1000 };
	int __attribute__((vector_size(16))) vec = { 1, 2, 3, 4 };
	T next(T t) { t.e = B; t.k += v.k++; return t; }
	void change(void) { x.l++; z *= z; flag = !flag; bits.lo++; bits.hi += 2; vec = vec * vec + A; }
	struct { char c[3]; } three = { "ab" };
	int third(void) { __typeof__(three) copy = three; three.c[2] = 'q'; return copy.c[1]; }
	T w = next(next(v));
	change();
	printf("%d %d %d %lx %g %g %d %u %u %d %d %d %c\n", w.e, w.k, v.k, x.l, __real__ z, __imag__ z, flag, bits.lo, bits.hi,
		vec[0], vec[3], third(), three.c[2]);
}

static int statics(void) {
	static int count = 5;
	static const char *const names[] = { "zero", "one" };
	int f(void) {
		static int count;
		extern int outside_count;
		return ++count + outside_count++;
	}
	int g(void) { return count++; }
	f(); f(); g();
	printf("%s %s %s\n", names[1], __func__, ({ const char *h(void) { return __func__; } h(); }));
	return f() * 100 + count;
}
int outside_count = 1000;

static void clean(int *p) { printf("clean %d\n", *p); }
static void cleanups(void) {
	int k __attribute__((cleanup(clean))) = 1;
	void set(int v) { int own __attribute__((cleanup(clean))) = v; k = v + 1; if (v > 5) return; own++; }
	set(3);
	set(8);
	void tidy(int *q) { printf("tidy %d %d\n", *q, k++); }
	int j __attribute__((cleanup(tidy))) = 4;
	int i __attribute__((cleanup(tidy))) = 5;
}

static int hidden(int x) {
	int f(int x) { { int x = 3; x++; if (x != 4) return 0; } return x; }
	int x2 = x;
	{
		int x = 100;
		int g(void) { return x + x2; }
		x2 += g() + f(7);
	}
	int printf(int a) { return a - x; }
	return x2 + printf(50);
}

static _Atomic int at;
static int others(int n) {
	_Atomic int own = 1;
	volatile int vol = n;
	char *text = "text";
	int *ptr = &n, **pp = &ptr;
	int (*fp)(int) = 0;
	int twice(int v) { own += v; at++; vol++; text++; **pp += 1; return v * 2; }
	int call(void) { return fp(n) + fp(1); }
	fp = twice;
	int r = call();
	return r * 1000 + own * 100 + vol * 10 + at + *text;
}

int main(void) {
	struct big b = { { 1, 2 }, 'c' };
	int arr[2] = { 0 };
	printf("%d\n", params(1, 'c', 1.5f, 3.0, (struct small){ 1, 2 }, b, 2.0L, 3, 1, 2, 3, 4, 8, 9, &b, arr));
	printf("%ld %d\n", b.v[0], arr[1]);
	b = result(3);
	printf("%ld %ld %ld %ld\n", b.v[0], b.v[1], b.v[2], b.v[3]);
	printf("%ld\n", registers(3));
	printf("%d\n", sum(3, 1, 1.5, 2, 2.5, 3, 3.5));
	printf("%d %d\n", arrays(4), arrays(1));
	types();
	printf("%d\n", statics());
	cleanups();
	printf("%d\n", hidden(6));
	printf("%d\n", others(2));
	return 0;
}
