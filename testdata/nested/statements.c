// Nested functions beside inline asm, computed goto, attributes, inline and
// noreturn functions, constructors and complex integers.
#include <stdio.h>
#include <stdlib.h>

static int asms(int n) {
	int out = 1;
	register long fixed __asm__("x20") = 7;
	void f(void) {
		__asm__("add %w0, %w0, %w1" : "+r"(out) : "r"(n));
		__asm__("str %w1, %0" : "=m"(n) : "r"(out + 1));
	}
	f();
	f();
	__asm__("add %0, %0, #1" : "+r"(fixed));
	return out * 1000 + n * 10 + (int)fixed;
}

static int threaded(const char *p) {
	int acc = 0;
	int run(int start) {
		static void *const op[] = { &&add, &&mul, &&end };
		int v = start;
		goto *op[*p++ - '0'];
	add: v += 3; acc++; goto *op[*p++ - '0'];
	mul: v *= 2; goto *op[*p++ - '0'];
	end: return v;
	}
	return run(1) * 100 + run(2) * 10 + acc;
}

static int order;
int main(int argc, char **argv) {
	__attribute__((constructor)) void before(void) { order = order * 10 + 1; }
	int noret(int k) {
		__attribute__((noreturn)) void fail(int v) { printf("fail %d %d\n", v, k); exit(0); }
		if (k > 2) fail(9);
		return k;
	}
	inline int in(int a) { return a + argc; }
	__attribute__((always_inline)) inline int al(int a) { return a - argc; }
	__attribute__((noinline, pure)) int pu(int a) { return a * argc; }
	_Complex int z = 3 + 4i;
	void conj(void) { z = ~z; z *= 2; }
	conj();
	printf("%d %d\n", order, asms(5));
	printf("%d\n", threaded("0102112"));
	printf("%d %d %d %d %d\n", in(1), al(1), pu(3), __real__ z, __imag__ z);
	const char *label(int i) {
		switch (i) { case 0 ... 3: return "low"; case 4: return ({ const char *s = "four"; s; }); }
		return "high";
	}
	printf("%s %s %s\n", label(2), label(4), label(9));
	noret(1);
	noret(3);
	return 1;
}
