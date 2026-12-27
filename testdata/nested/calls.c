// Direct calls, recursion, declarations with auto, functions in blocks and in
// statement expressions, old-style definitions, and trampolines.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static int depth(int a) {
	int two(int b) {
		int three(int c) {
			int four(int d) { a += d; b++; c--; return a + b + c + d; }
			return four(c) + (c > 0 ? three(c - 1) : 0) + b;
		}
		return three(b) + a;
	}
	int r = two(3);
	return r * 100 + a;
}

static int mutual(int n) {
	auto int odd(int);
	int steps = 0;
	int even(int k) { steps++; return k == 0 ? 1 : odd(k - 1); }
	int odd(int k) { steps++; return k == 0 ? 0 : even(k - 1); }
	return even(n) * 1000 + steps;
}

// Each activation of outer has its own trampoline and its own variables.
static int outer(int n, int (*up)(void)) {
	int mine = n * n;
	int get(void) { return mine++ + (up ? up() : 0); }
	if (n == 0) return get() + get();
	int r = outer(n - 1, get);
	return r + mine;
}

static int (*kept[4])(void);
static int two_alive(int n) {
	int v = n * 10;
	int get(void) { return v++; }
	kept[n] = get;
	if (n < 3) return two_alive(n + 1);
	int s = 0;
	for (int i = 0; i < 4; i++) s = s * 100 + kept[i]();
	for (int i = 0; i < 4; i++) for (int j = 0; j < i; j++) if (kept[i] == kept[j]) return -1;
	return s;
}

struct item { int key; double w; };
static void sorting(int by) {
	struct item it[7] = { { 3, 1 }, { 1, 5 }, { 7, 2 }, { 2, 9 }, { 5, 0.5 }, { 4, 4 }, { 6, 3 } };
	int compares = 0;
	int cmp(const void *a, const void *b) {
		const struct item *x = a, *y = b;
		compares++;
		if (by == 0) return x->key - y->key;
		return (x->w > y->w) - (x->w < y->w);
	}
	qsort(it, 7, sizeof *it, cmp);
	for (int i = 0; i < 7; i++) printf("%d ", it[i].key);
	struct item k = { .key = 4, .w = 4 };
	printf("%d %d\n", (int)((struct item *)bsearch(&k, it, 7, sizeof *it, cmp) - it), compares > 7);
}

// More arguments than registers go through a trampoline as they are.
static double apply(double (*f)(int, double, int, int, int, int, int, int, int, int, double, char)) {
	return f(1, 2.5, 3, 4, 5, 6, 7, 8, 9, 10, 11.5, 'x');
}
static double many(double k) {
	double f(int a, double b, int c, int d, int e, int g, int h, int i, int j, int l, double m, char n) {
		return k + a * b + c - d + e - g + h - i + j * l + m + n;
	}
	return apply(f) + apply(&f) + apply(*f);
}

struct pair { long a, b; };
struct wide { long v[5]; };
static struct wide through(struct wide (*f)(struct pair), struct pair p) { return f(p); }
static long results(long base) {
	struct wide f(struct pair p) { return (struct wide){ { p.a + base, p.b, base } }; }
	struct wide w = through(f, (struct pair){ 1, 2 });
	return w.v[0] * 100 + w.v[1] * 10 + w.v[2];
}

static int variadic(int k) {
	int f(int n, ...) {
		__builtin_va_list ap;
		__builtin_va_start(ap, n);
		int s = k;
		while (n--) s += __builtin_va_arg(ap, int) + (int)__builtin_va_arg(ap, double);
		__builtin_va_end(ap);
		return s;
	}
	int (*p)(int, ...) = f;
	return p(2, 1, 2.0, 3, 4.0) * f(1, 1, 1.0);
}

static int old(int x) {
	int f(a, c) char a; double c; { return x + a + (int)c; }
	int g() { return x; }
	return f(1, 2.0) * 10 + g();
}

static int blocks(int n) {
	int s = 0;
	for (int i = 0; i < n; i++) {
		int f(void) { return i * n; }
		if (i & 1) {
			int f(void) { return -i; }
			s += f();
		} else {
			s += f();
		}
		s += ({ int g(int k) { return k + i; } g(1); });
		switch (i) {
			int h(void) { return 1000; }
		case 2: s += h(); break;
		default: ;
		}
	}
	return s;
}

// One that uses nothing of the enclosing functions is as good as a global one.
static int (*escapes(void))(int) {
	int plain(int a) { return a + 1; }
	int calls(int a) { return plain(a) * 2; }
	return calls;
}

static int sizes(int n) {
	__typeof__(({ int f(void) { return n; } f(); })) t = sizeof(({ long g(void) { return n; } g(); }));
	return t;
}

static int in_loop(void) {
	int total = 0;
	for (int i = 0; i < 1000; i++) {
		char buf[1000 + i];
		void put(void) { buf[i] = i; total += buf[i]; }
		void (*p)(void) = put;
		p();
	}
	return total;
}

static int compare_address(int v) {
	int f(void) { return v; }
	int (*a)(void) = f, (*b)(void) = f;
	int (*from(void))(void) { return f; }
	return (a == b) + (a == from()) * 2 + (f != 0) * 4;
}

int main(void) {
	printf("%d\n", depth(1));
	printf("%d %d\n", mutual(10), mutual(7));
	printf("%d\n", outer(4, 0));
	printf("%d\n", two_alive(0));
	sorting(0);
	sorting(1);
	printf("%g\n", many(0.5));
	printf("%ld\n", results(7));
	printf("%d\n", variadic(5));
	printf("%d\n", old(4));
	printf("%d\n", blocks(6));
	printf("%d\n", escapes()(4));
	printf("%d\n", sizes(4));
	printf("%d\n", in_loop());
	printf("%d\n", compare_address(3));
	return 0;
}
