// The type by which _Generic selects for a bit-field. As in gcc, a bit-field
// narrower than its declared type has a type of its own width: the standard
// type of that many bits if there is one (a long long of 32 bits is an int, an
// unsigned long of 8 an unsigned char), and otherwise a type that no type name
// denotes, so that only "default" is left. The promotions make an int of what
// fits in one. Expected output is gcc's.
#include <stdio.h>

#define K(e) _Generic((e), char: 'c', signed char: 'a', unsigned char: 'h', \
	short: 's', unsigned short: 't', int: 'i', unsigned: 'j', _Bool: 'b', \
	long: 'l', unsigned long: 'm', long long: 'x', unsigned long long: 'y', default: '-')

struct bits {
	unsigned a : 3;
	unsigned b : 32;
	int c : 5;
	int d : 32;
	unsigned char e : 3;
	unsigned char f : 8;
	long g : 40;
	long h : 64;
	unsigned long long i : 64;
	_Bool j : 1;
	unsigned short k : 16;
	long long l : 32;
	unsigned long m : 8;
	long long n : 64;
	unsigned long long o : 16;
	signed char p : 8;
	char q : 8;
	short r : 8;
} v;

static int n;
static void show(int k)
{
	printf("%c", k);
	if (++n % 18 == 0)
		printf("\n");
}
#define T(e) show(K(e))
#define ALL(X) T(X(a)); T(X(b)); T(X(c)); T(X(d)); T(X(e)); T(X(f)); T(X(g)); T(X(h)); T(X(i)); \
	T(X(j)); T(X(k)); T(X(l)); T(X(m)); T(X(n)); T(X(o)); T(X(p)); T(X(q)); T(X(r))

#define FIELD(x) v.x
#define PLUS(x) +v.x
#define ASSIGN(x) v.x = 1
#define COMMA(x) (0, v.x)
#define INCR(x) v.x++
#define PREDEC(x) --v.x
#define ADD(x) v.x + 1
#define ADDL(x) v.x + 1L
#define SHIFT(x) v.x << 2
#define COND(x) 1 ? v.x : v.x
#define ADDSELF(x) v.x + v.x
#define COMPOUND(x) v.x += 1

int main(void)
{
	ALL(FIELD);
	ALL(PLUS);
	ALL(ASSIGN);
	ALL(COMMA);
	ALL(INCR);
	ALL(PREDEC);
	ALL(ADD);
	ALL(ADDL);
	ALL(SHIFT);
	ALL(COND);
	ALL(ADDSELF);
	ALL(COMPOUND);
	return 0;
}
