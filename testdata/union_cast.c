/* GNU C: a cast to a union type makes a union from a value that has the type
   of one of its members; it is "(union u){ .member = value }" for the first
   such member, except that it is not an lvalue. */
int printf(const char *, ...);
union u { int i; double d; char *p; };
struct s { int a, b; };
enum color { RED, GREEN = 5 };
union v { struct s s; long l; unsigned un; const char *cp; enum color col; int same1, same2; };
typedef union u U;

static int take(union u x) { return x.i; }
static double taked(U x) { return x.d * 2; }
static union u make(double d) { return (union u)d; }
static union u fixed = (union u)3;
static union v fixed2[] = { (union v)7L, (union v)9u, (union v)GREEN };
static int calls;
static int next(void) { return ++calls * 11; }

int main(void) {
	int i = 42; double d = 2.5; char *p = "hi"; const int ci = 8; enum color col = GREEN;
	union u a = (union u)i, b = (union u)d, c = (union u)p, e = (const union u)ci, f = (union u)"lit";
	struct s sv = { 3, 4 };
	union v w = (union v)sv, x = (union v)(const char *)"cp", y = (union v)col, z = (union v)(i + 1L);
	printf("%d %g %s %d %s\n", a.i, b.d, c.p, e.i, f.p);
	printf("%d %d %s %d %ld\n", w.s.a, w.s.b, x.cp, y.col, z.l);
	printf("%d %d %g %g\n", take((union u)7), ((union u)i).i, ((union u)(d * 2)).d, taked((U)1.25));
	printf("%g %d %ld %u %d\n", make(0.5).d, fixed.i, fixed2[0].l, fixed2[1].un, fixed2[2].same1);
	/* evaluated once each time, like any other expression */
	int sum = 0;
	for (int k = 0; k < 3; k++) {
		union u t = (union u)next();
		sum += t.i + ((union u)(k * 2)).i;
	}
	printf("%d %d\n", sum, calls);
	a = (union u)d;
	b = i ? (union u)i : (union u)d;
	union u arr[] = { (union u)1, (union u)2.5, (union u)p, [4] = (union u)(i, d) };
	printf("%g %d %d %g %s %g %d\n", a.d, b.i, arr[0].i, arr[1].d, arr[2].p, arr[4].d, (int)(sizeof arr / sizeof arr[0]));
	printf("%d %d %d\n", (int)sizeof((union u)i), ((union v)({ int t = i; t + 1; })).same1, __builtin_types_compatible_p(__typeof__((union u)i), union u));
	/* a union cast to its own type is the value itself */
	union u same = (union u)a;
	printf("%g\n", same.d);
	return 0;
}
