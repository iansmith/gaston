// A static function with the name of one of gcc's built-in functions is the
// program's own, whatever its type: a call of it calls it, also when only its
// declaration has been seen, and when its definition does not say "static"
// again. gaston took the call for the built-in operation unless the
// definition came first.
int printf(const char *, ...);

static int abs(int a);
static long labs(long);
static long long llabs(long long);
static double fabs(double);
static long imaxabs();

static int before(void)
{
	volatile int c = -3;
	return abs(c) + labs(c) + llabs(c) + (int)fabs(c) + (int)imaxabs(c);
}

static int abs(int a) { return 100; }
static long labs(long a) { return 2000; }
long long llabs(long long a) { return 30000; } // internal linkage, from the declaration
static double fabs(double a) { return 400000; }
static long imaxabs(long a) { return 5000000; }

static int after(void)
{
	volatile int c = -3;
	return abs(c) + labs(c) + llabs(c) + (int)fabs(c) + (int)imaxabs(c);
}

int main(void)
{
	volatile int c = -3;
	printf("%d %d\n", before(), after());
	// The built-in functions are there still, by their own names.
	printf("%d %ld %lld %g %g\n", __builtin_abs(c), __builtin_labs(c), __builtin_llabs(c), __builtin_fabs(c),
	       (double)__builtin_fabsf(c));
	return 0;
}
