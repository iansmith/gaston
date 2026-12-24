// Case ranges where a label is not simply in the body of its switch: in an
// inline function, with enumeration constants of a block, in code that is not
// reached, in a statement expression, beside a variable length array.
int printf(const char *, ...);
static inline int in(int x) { switch (x) { case 1 ... 3: return 10; case 4 ... 6: return 20; } return 0; }
static int block(int x)
{
	enum { LO = 2, HI = 4 };
	{
		enum { HI = 6 };
		switch (x) { case LO ... HI: return 1; }
	}
	switch (x) { case LO ... HI: return 2; case HI + 1 ... HI + 3: return 3; }
	return 0;
}
static int dead(int x)
{
	int r = 0;
	if (0) {
		switch (x) { case 1 ... 3: r = 5; }
	}
	switch (x) {
	case 0:
		if (0) {
	case 7 ... 9:
			r += 70;
		}
		r += 1;
		break;
	case 10 ... 12:
		r = ({ int t; switch (x) { case 10 ... 11: t = 100; break; default: t = 200; } t; });
	}
	return r;
}
static int vla(int n, int x)
{
	switch (x) {
	case 1 ... 2: return 1;
	case 3 ... 4: { int a[n]; a[0] = x; return a[0] + 10; }
	}
	return 0;
}
static int chars(const char *s)
{
	int n = 0;
	for (; *s; s++)
		switch (*s) {
		case 'a' ... 'm': n += 1; break;
		case 'n' ... 'z': n += 100; break;
		case '\0' + 1 ... ' ': n += 10000; break;
		case sizeof(int) * 12 ... sizeof(long) * 7 + 1: n += 1000000; break; /* '0' to '9' */
		}
	return n;
}
static long shifts(unsigned long x)
{
	switch (x >> 60) { case 0 ... 7: return 1; case 8 ... 15: return 2; }
	return 0;
}
int main(void)
{
	printf("%d %d %d %d\n", in(1), in(6), in(7), in(3) + in(4));
	printf("%d %d %d %d %d %d\n", block(2), block(5), block(6), block(7), block(8), block(1));
	printf("%d %d %d %d %d %d\n", dead(0), dead(2), dead(8), dead(10), dead(12), dead(13));
	printf("%d %d %d\n", vla(3, 1), vla(3, 4), vla(3, 5));
	printf("%d\n", chars("hello, world 42"));
	printf("%ld %ld\n", shifts(1), shifts(~0UL));
	return 0;
}
