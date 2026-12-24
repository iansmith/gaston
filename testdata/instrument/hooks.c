/* -finstrument-functions: every function calls __cyg_profile_func_enter on
   entry and __cyg_profile_func_exit before each return, with its own address
   and the address it returns to; the value it returns is computed before the
   exit hook runs. Functions with no_instrument_function call neither. */
#include <stdio.h>
#include <stdarg.h>

#define QUIET __attribute__((no_instrument_function))

struct big { long a, b, c, d, e; };
struct pair { double x, y; };

int leaf(int x);
static int twice(int x);
double halve(double x);
struct big make(long seed);
struct pair swap(struct pair p);
void nothing(void);
int early(int x);
int fact(int n);
int sum(int n, ...);
static inline int inl(int x) { return x + 100; }
int quiet(int x) QUIET;
int excluded_by_name(int x);
int main(void) QUIET;

static struct { void *fn; const char *name; } names[] = {
	{leaf, "leaf"}, {twice, "twice"}, {halve, "halve"}, {make, "make"}, {swap, "swap"}, {nothing, "nothing"},
	{early, "early"}, {fact, "fact"}, {sum, "sum"}, {inl, "inl"}, {quiet, "quiet"},
	{excluded_by_name, "excluded_by_name"}, {main, "main"},
};

static int depth, global;

QUIET static const char *name_of(void *fn)
{
	for (unsigned i = 0; i < sizeof names / sizeof names[0]; i++)
		if (names[i].fn == fn)
			return names[i].name;
	return "?";
}

/* The functions of this file are in the order of their definitions, so a
   return address into main lies between main and the function after it. */
int after_main(void) QUIET;

QUIET static const char *site_of(void *site)
{
	return (char *)site > (char *)main && (char *)site < (char *)after_main ? "main" : "elsewhere";
}

QUIET void __cyg_profile_func_enter(void *fn, void *site)
{
	printf("%*senter %s from %s\n", depth++ * 2, "", name_of(fn), site_of(site));
}

QUIET void __cyg_profile_func_exit(void *fn, void *site)
{
	printf("%*sexit %s to %s\n", --depth * 2, "", name_of(fn), site_of(site));
	global = -1; /* too late to change what the function returns */
}

int leaf(int x) { return x + 1; }
static int twice(int x) { return leaf(x) + leaf(x + 10); }
double halve(double x) { return x / 2; }
struct big make(long seed) { struct big b = {seed, seed + 1, seed + 2, seed + 3, seed + 4}; return b; }
struct pair swap(struct pair p) { struct pair q = {p.y, p.x}; return q; }
void nothing(void) {}

int early(int x)
{
	if (x < 0)
		return -1;
	for (int i = 0; i < 3; i++)
		if (i == x)
			return i * 10;
	return 99;
}

int fact(int n) { return n < 2 ? 1 : n * fact(n - 1); }

int sum(int n, ...)
{
	va_list ap;
	int s = 0;
	va_start(ap, n);
	while (n--)
		s += va_arg(ap, int);
	va_end(ap);
	return s;
}

int quiet(int x) { return leaf(x) * 2; }
int excluded_by_name(int x) { return x; }
int returns_global(void) { global = 7; return global; }

int main(void)
{
	struct big b;
	struct pair p = {1.5, 2.5};
	int (*fp)(int) = leaf;
	printf("%d\n", leaf(1));
	printf("%d\n", twice(2));
	printf("%g\n", halve(5));
	b = make(10);
	printf("%ld %ld\n", b.a, b.e);
	p = swap(p);
	printf("%g %g\n", p.x, p.y);
	nothing();
	printf("%d %d %d\n", early(-5), early(2), early(7));
	printf("%d\n", fact(3));
	printf("%d\n", sum(3, 1, 2, 3));
	printf("%d\n", inl(1));
	printf("%d\n", quiet(4));
	printf("%d\n", excluded_by_name(5));
	printf("%d\n", fp(6));
	printf("%d %d\n", returns_global(), global);
	return 0;
}

int after_main(void) { return 0; }
