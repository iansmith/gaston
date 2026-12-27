// The one half: calls through pointers what the other compiler's nested
// functions are, and has some of its own that the other half calls.
#include <stdlib.h>
#include "mixed.h"

long call_long(long (*f)(int, struct pair), int n) {
	register long s = 1;
	for (int i = 0; i < n; i++) s = s * 3 + f(i, (struct pair){ i, 2 * i });
	return s;
}
double call_double(double (*f)(double, float), double x) { return f(x, 2.5f) + f(x + 1, 0.5f); }
struct wide call_wide(struct wide (*f)(int), int k) {
	struct wide w = f(k);
	w.v[0]++;
	return w;
}
void each(int n, void (*f)(int, void *), void *arg) {
	// Values in registers that a goto out of f must not need, and that f keeps.
	long a = n, b = n + 1, c = n + 2, d = n + 3, e = n + 4, g = n + 5, h = n + 6, k = n + 7;
	for (int i = 0; i < n; i++) {
		f(i, arg);
		a += b; b ^= c; c += d; d ^= e; e += g; g ^= h; h += k; k ^= a;
	}
	sink = a + b + c + d + e + g + h + k;
}
long sink;

int with_own(int n, int (*user)(int (*)(int), int)) {
	int calls = 0;
	int own(int k) { calls++; return k * n; }
	return user(own, 5) * 10 + calls;
}
int with_goto(int n, void (*user)(void (*)(int))) {
	__label__ out;
	int got = -1;
	void leave(int k) { got = k + n; if (k > 2) goto out; }
	user(leave);
	return 1000 + got;
out:
	return got;
}
