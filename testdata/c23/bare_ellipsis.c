/* C23: a function of only "...", va_start with one argument, f() is f(void). */
#include <stdarg.h>
#include <stdio.h>

int sum(...) {
	va_list ap;
	int n, s = 0;
	va_start(ap);
	n = va_arg(ap, int);
	while (n-- > 0)
		s += va_arg(ap, int);
	va_end(ap);
	return s;
}

double mixed(...) {
	va_list ap, two;
	double r = 0;
	va_start(ap);
	va_copy(two, ap);
	for (int i = 0; i < 10; i++) {
		r = r * 2 + va_arg(ap, int);
		r += va_arg(ap, double);
	}
	r += va_arg(two, int);
	va_end(two);
	va_end(ap);
	return r;
}

struct big { long a, b, c; };
struct big make(...) {
	va_list ap;
	struct big r;
	va_start(ap);
	r.a = va_arg(ap, long);
	r.b = va_arg(ap, long);
	r = (struct big){r.a, r.b, va_arg(ap, struct big).c};
	va_end(ap);
	return r;
}

int after(int a, ...) {
	va_list ap;
	int r;
	va_start(ap);
	r = va_arg(ap, int);
	va_end(ap);
	va_start(ap, a);
	r = r * 10 + va_arg(ap, int);
	va_end(ap);
	va_start(ap, a, anything at all);
	r = r * 10 + va_arg(ap, int);
	va_end(ap);
	return r;
}

int none() { return 7; }
int (*pick())(...) { return sum; }

int main() {
	struct big b = {1, 2, 3};
	int (*p)(...) = sum;
	int (*q)(void) = none;
	printf("%d %d\n", sum(0), sum(9, 1, 2, 3, 4, 5, 6, 7, 8, 9));
	printf("%g\n", mixed(1, .5, 2, .5, 3, .5, 4, .5, 5, .5, 6, .5, 7, .5, 8, .5, 9, .5, 10, .5));
	b = make(4L, 5L, b);
	printf("%ld %ld %ld\n", b.a, b.b, b.c);
	printf("%d\n", after(1, 2));
	printf("%d %d %d\n", p(2, 40, 2), q(), pick()(1, 5));
	return 0;
}
