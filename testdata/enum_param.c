/* The parameters of a function definition have complete types. An enum that
   the prototype referred to before its definition (GNU C) is complete in a
   definition that follows it, and one that a later parameter of the same list
   defines is complete for the earlier parameter too. */
int printf(const char *, ...);
enum later;
int two(int, enum later);
int one(enum later);
int three(enum later, double, const enum later);
enum later { XA, XB = 1L << 40 };
int two(int a, enum later b) { return a + sizeof b + (b == XB); }
int one(enum later b) { return sizeof b + (b == XB); }
int three(enum later a, double d, const enum later b) { return (b - a) + (int)d + sizeof a; }
static int list(enum f a, enum f { FA = -5, FB } b) { return a + b + sizeof a; }
static int old(a, b) enum g a; enum g { GA = 1L << 35, GB } b; { return (a == GA) + (b == GB) + sizeof a; }
int main(void) {
	int (*p)(int, enum later) = two;
	int (*q)(enum later) = one;
	printf("%d %d %d %d %d\n", two(1, XB), one(XB), three(XB, 2.5, XB + 1), p(2, XB + 1), q(XA));
	printf("%d %d\n", list(-5, -4), old(1L << 35, (1L << 35) + 1));
	return 0;
}
