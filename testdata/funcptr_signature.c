/* Calls through function pointers use the pointed-to function's signature:
   arguments are converted to its parameter types and the result has its
   return type. */
extern int printf(const char *fmt, ...);

typedef double (*unary_fn)(double);
typedef double binary_fn(double, double);
typedef unsigned long (*wide_fn)(int);

struct ops {
	double (*scale)(double, int);
	unary_fn half;
	char *(*name)(int);
};

double half(double x) { return x / 2; }
double add(double a, double b) { return a + b; }
double scale(double x, int n) { return x * n; }
unsigned long wide(int n) { return 0x123456789UL + n; }
char *name(int i) { return i ? "one" : "zero"; }
double (*pick(int which))(double) { return half; }

double apply(double (*f)(double), double x) { return f(x); }
double apply2(binary_fn *f, int a, int b) { return f(a, b); }
double apply3(binary_fn f, int a, int b) { return (*f)(a, b); }

double (*global_fn)(double);

int main(void) {
	struct ops o;
	struct ops *p = &o;
	unary_fn h = half;
	double (*s)(double, int) = scale;
	wide_fn w = wide;
	unary_fn *hp = &h;
	global_fn = half;
	o.scale = scale;
	o.half = &half;
	o.name = name;

	printf("%g %g %g\n", h(3), (*h)(5), h(3) + 1);
	printf("%g %g\n", s(1.5, 4), (*s)(2, 4));
	printf("%g %g\n", o.half(7), p->scale(3, 3));
	printf("%g\n", (*p->half)(9));
	printf("%s %s\n", o.name(0), p->name(1));
	printf("%lx\n", w(1));
	printf("%g %g %g\n", apply(half, 11), apply2(add, 1, 2), apply3(add, 3, 4));
	printf("%g %g\n", global_fn(13), pick(0)(15));
	printf("%g %g\n", (*hp)(17), (**hp)(19));
	printf("%g\n", ((double (*)(double))half)(21));
	return 0;
}
