/* A _Bool bit-field holds whether the value given to it is nonzero, not the
   low bit of that value: in a static initializer as in an automatic one and
   in an assignment. */
int printf(const char *, ...);
struct flags { _Bool a : 1, b : 1, c : 1, d : 1; int k : 4; _Bool e : 1; unsigned u : 3; };
static struct flags s1 = { 2, 0.5, 4L << 32, 256, 5, -2, 6 };
static struct flags s2 = { 0, 0.0, 0L, 1, -3, 3 > 2, 7 };
static struct flags sa[2] = { [0 ... 1] = { 4, 0, 8, 0, 1, 16, 2 } };
static struct { struct flags in; _Bool wide : 1; } nested = { { .c = 6, .e = 1e-30 }, 0x100 };
static union { _Bool b : 1; int i; } un = { 0x10 };

static void show(const char *what, struct flags f)
{
	printf("%s: %d %d %d %d %d %d %d\n", what, f.a, f.b, f.c, f.d, f.k, f.e, f.u);
}

int main(void)
{
	static struct flags local = { 2, 2, 0, 2, -1, 2, 1 };
	struct flags a1 = { 2, 0.5, 4L << 32, 256, 5, -2, 6 };
	struct flags a2 = { 0 };
	int two = 2;
	double half = 0.5;

	show("s1", s1);
	show("s2", s2);
	show("sa[0]", sa[0]);
	show("sa[1]", sa[1]);
	show("nested", nested.in);
	printf("wide %d, union %d\n", nested.wide, un.b);
	show("static local", local);
	show("a1", a1);
	a2.a = two;
	a2.b = half;
	a2.c = 4;
	a2.d = two - 2;
	a2.e = (long)two << 40;
	show("a2", a2);
	show("literal", (struct flags){ 8, 0, 8, 0, 2, 8, 3 });
	return 0;
}
