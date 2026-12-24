/* C23: enums with a fixed underlying type. */
#include <stdarg.h>
#include <stdio.h>

enum color : unsigned char { RED, GREEN = 200, BLUE };
enum big : unsigned long long { SMALL = 1, HUGE = 0xffffffffffffffff };
enum flag : bool { OFF, ON };
enum later : short;
struct holder { char c; enum later l; enum color v; enum big b; } h = {1, -300, BLUE, HUGE};
enum later : short { MINUS = -5, NEXT };
enum letter : char { LA = 'a', LB };
typedef signed char tiny;
enum t : tiny { T1 = -128, T2 = T1 + 1, T3 = 127 };
enum q : typeof(1L) { Q = 1L << 40 };

_Static_assert(sizeof(enum color) == 1 && sizeof RED == 1 && sizeof(+RED) == sizeof(int));
_Static_assert(sizeof(enum big) == 8 && sizeof SMALL == 8 && sizeof(struct holder) == 16);
_Static_assert(_Generic(RED, unsigned char: 1, default: 0) && _Generic((enum later)0, short: 1, default: 0));
_Static_assert(_Generic(HUGE, unsigned long long: 1, unsigned long: 2) == 1 && _Generic(ON, bool: 1, default: 0));
_Static_assert(_Generic(LA, char: 1, default: 0) && _Generic(Q, long: 1, default: 0));

static enum color bump(enum color c) { return c + 100; }
static enum flag truth(int x) { return x; }
static long total(int n, ...) {
	va_list ap;
	long s = 0;
	va_start(ap, n);
	while (n--)
		s += va_arg(ap, int);
	va_end(ap);
	return s;
}
static const char *name(enum color c) {
	switch (c) {
	case RED: return "red";
	case GREEN: return "green";
	case BLUE: return "blue";
	}
	return "none";
}

int main(void) {
	enum color c = GREEN, all[3] = {RED, GREEN, BLUE}, *p = all;
	unsigned char *bytes = p;
	enum t t = T3;
	struct { enum color a : 3; enum later b : 4; enum flag f : 1; } bits = {13, MINUS, 5};
	printf("%d %d %d %d\n", bump(c), bump(BLUE), truth(8), truth(0));
	printf("%d %d %d %d %d\n", h.l, h.v, h.b == HUGE, HUGE > 0, MINUS);
	printf("%d %d %d\n", NEXT, LB, T2);
	printf("%s %s %s\n", name(bytes[0]), name(bytes[2]), name(3));
	t++;
	printf("%d %d %d %d\n", t, bits.a, bits.b, bits.f);
	printf("%ld %ld\n", total(3, GREEN, MINUS, ON), (long)Q);
	{
		enum color : int { WIDE = 70000 };
		enum color x = WIDE;
		printf("%d %d\n", x, (int)sizeof x);
	}
	return sizeof(enum color) - 1;
}
