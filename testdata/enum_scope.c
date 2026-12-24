/* The definition of an enum in a block that has not declared the tag makes a
   new type, whatever enclosing scopes have under the tag (C11 6.7.2.3p4-5):
   the type outside stays what it was, complete or not. */
int printf(const char *, ...);
enum small { S0, S1 };
enum small sv = S1;
enum later *lp;
extern enum later lo;
static int inner(void) {
	enum small { W0 = 1L << 40, W1 };
	enum small w = W1;
	enum later { L9 = 9 } lv = L9;
	enum later *ilp = &lv;
	{
		enum small { N0 = -1 } n = N0;
		printf("%d %d\n", (int)sizeof n, n < 0);
	}
	printf("%d %d %d %d\n", (int)sizeof w, (int)sizeof(enum small), w == W0 + 1, *ilp);
	return sizeof sv;
}
static int param(enum small { P0 = 1L << 40 } *p, int n) {
	enum small v = P0;
	return sizeof *p + sizeof v + n;
}
static int own(void) {
	enum mine *p, **pp = &p;
	enum mine { O0 = -1L << 40 } v = O0;
	p = &v;
	{
		enum mine *q = p;
		enum mine { Q0 } qv = Q0;
		return sizeof *p + (**pp < 0) + sizeof *q + sizeof qv;
	}
}
enum later { L0, L1 = 1L << 40 };
enum later lo = L1;
int main(void) {
	enum small m = S1;
	lp = &lo;
	printf("%d\n", inner());
	printf("%d %d\n", param(0, 1), own());
	printf("%d %d %d %d\n", (int)sizeof m, (int)sizeof(enum small), (int)sizeof *lp, *lp == L1);
	return 0;
}
