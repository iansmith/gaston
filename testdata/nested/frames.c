// Frames that are large, aligned to more than the stack is, or moved by alloca,
// setjmp beside a nonlocal goto, and other ways to reach an outer object.
#include <alloca.h>
#include <setjmp.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

static int apply(int (*f)(int), int k) { return f(k); }

static int large(int n) {
	__label__ out;
	char a[70000];
	int x = n;
	char b[40000];
	int y = 0;
	int f(int k) { char c[50000]; c[k] = a[69999] + b[39999]; x += c[k]; if (k == 3) goto out; return x; }
	a[69999] = 1; b[39999] = 2;
	y = apply(f, 2);
	apply(f, 3);
	return -1;
out:
	return x * 100 + y;
}

static int aligned(int n) {
	__label__ out;
	_Alignas(64) int v[4] = { n, 1, 2, 3 };
	int w = 5;
	int f(int k) {
		_Alignas(128) int z = k;
		int g(int j) { z += j; v[1] += z; return (uintptr_t)&z % 128 || (uintptr_t)v % 64; }
		if (apply(g, 3)) return 1000;
		if (k == 9) goto out;
		return v[1] + w++;
	}
	int r = apply(f, 1) + f(2);
	f(9);
	return -1;
out:
	return r * 100 + v[1] + w + (uintptr_t)v % 64;
}

static int with_alloca(int n) {
	int s = 0;
	for (int i = 0; i < 3; i++) {
		__label__ next;
		char *p = alloca(100 + n);
		memset(p, i + 1, 100 + n);
		void f(void) { char *q = alloca(1000); memset(q, 9, 1000); p[0]++; goto next; }
		f();
		s = -1000;
	next:;
		char fill[200];
		memset(fill, 77, sizeof fill);
		s += p[0] + p[99] + fill[5] - 77;
	}
	return s;
}

static int jumps(int n) {
	__label__ out;
	jmp_buf env;
	volatile int count = 0;
	void inner(int k) { count++; if (k == 0) longjmp(env, 7); if (k == 100) goto out; inner(k - 1); }
	int r = setjmp(env);
	if (count < 20) inner(n);
	inner(100);
	return -1;
out:
	return count * 1000 + r;
}

static int pointers(int n) {
	int v[3] = { 1, 2, 3 }, *p = v, m[2][2] = { { 1, 2 }, { 3, 4 } };
	struct s { int k; struct s *next; int a[3]; } s1 = { 1, 0, { 4, 5, 6 } }, s2 = { 2, &s1, { 7, 8, 9 } }, *q = &s2;
	int f(int k) {
		*p++ += k;
		m[1][k & 1] = v[0];
		q->next->a[k] = q->a[k];
		q = q->next;
		__typeof__(s1) copy = s2;
		__auto_type e = &v[2];
		*e *= sizeof m / sizeof *m;
		return copy.a[1] + ((struct s){ .k = n }).k;
	}
	return apply(f, 1) * 1000 + v[0] * 100 + v[2] * 10 + m[1][1] + s1.a[1] + q->k + (p - v);
}

static __attribute__((noinline)) void *frame_of(void) {
	void *here = __builtin_frame_address(0);
	__attribute__((noinline)) int f(void) { return __builtin_frame_address(0) != here; }
	return f() ? here : 0;
}

static int shadow_types(void) {
	typedef long T;
	struct s { T a, b; };
	int f(void) { typedef char T; struct s { T a, b; }; return sizeof(struct s) * 100 + sizeof(T); }
	int g(void) { return sizeof(struct s) * 100 + sizeof(T); }
	return f() * 10000 + g();
}

static int unevaluated(int n) {
	int calls = 0;
	int f(void) { calls++; return 1; }
	int s = sizeof(f()) + _Alignof(__typeof__(f())) + _Generic(f, int (*)(void): 2, default: 90);
	return s * 10 + calls + __builtin_types_compatible_p(__typeof__(f), int(void)) + __builtin_constant_p(f());
}

static int conditional(int n) {
	int a(int k) { return k + n; }
	int b(int k) { return k * n; }
	int (*tab[])(int) = { a, b, n > 2 ? a : b };
	struct { int (*f)(int); } s = { .f = b };
	int r = 0;
	for (int i = 0; i < 3; i++) r = r * 100 + tab[i](i + 5);
	return r + s.f(1) + (n > 3 ? a : b)(1) + (*&a)(2) + (**a)(3);
}

int main(void) {
	printf("%d\n%d\n%d\n%d\n%d\n", large(5), aligned(7), with_alloca(50), jumps(2), pointers(3));
	printf("%d\n%d\n%d\n%d\n", frame_of() != 0, shadow_types(), unevaluated(2), conditional(3));
	return 0;
}
