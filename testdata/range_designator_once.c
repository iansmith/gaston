/* The value of a range designator is evaluated once, whatever it initializes:
   bit-fields, unions, floating-point, 128-bit and struct values, pointers. */
int printf(const char *, ...);
struct bf { unsigned a : 3; int b : 5; unsigned c : 9; char d; };
union u { int i; double d; };
struct w { char tag; double d; float f; __int128 big; long double ld; void *p; };
static int calls; static int next(void) { return ++calls; }
static double fnext(void) { return ++calls + 0.5; }
static struct bf mkbf(void) { calls++; return (struct bf){ 5, -3, 300, 'q' }; }
static int g1, g2;
static int *sp[4] = { [0 ... 3] = &g1, [1 ... 2] = &g2 };
static struct bf sb[3] = { [0 ... 2] = { 7, -1, 511, 'x' }, [1].b = 2 };
static union u su[3] = { [0 ... 2] = { .d = 1.5 }, [0 ... 1].i = 3 };
static struct w sw[2] = { [0 ... 1] = { 't', 2.5, 1.25f, (__int128)77, 3.5L, &g1 } };
static int (*sf[3])(void) = { [0 ... 2] = next };
static const char *ss[3][2] = { [0 ... 2] = { [0 ... 1] = "s" }, [1][1] = "t" };
static short s3d[2][2][3] = { [0 ... 1][0 ... 1][0 ... 2] = 1, [1][0 ... 1][1] = 2 };
static _Bool sbool[5] = { [1 ... 3] = 7 };
static struct { int a[4]; int n; } snest[2] = { [0 ... 1] = { .a = { [1 ... 2] = 9 }, .n = 4 } };
int main(void) {
	printf("%d %d %d %d\n", sp[0] == &g1, sp[1] == &g2, sp[2] == &g2, sp[3] == &g1);
	for (int i = 0; i < 3; i++) printf("(%d %d %d %c)", sb[i].a, sb[i].b, sb[i].c, sb[i].d); printf("\n");
	printf("%d %d %g\n", su[0].i, su[1].i, su[2].d);
	for (int i = 0; i < 2; i++) printf("%c %g %g %d %Lg %d\n", sw[i].tag, sw[i].d, sw[i].f, (int)sw[i].big, sw[i].ld, sw[i].p == &g1);
	printf("%d %d\n", sf[0] == next, sf[2] == next);
	for (int i = 0; i < 3; i++) printf("%s%s ", ss[i][0], ss[i][1]); printf("\n");
	for (int i = 0; i < 2; i++) for (int j = 0; j < 2; j++) printf("%d%d%d ", s3d[i][j][0], s3d[i][j][1], s3d[i][j][2]); printf("\n");
	printf("%d%d%d%d%d\n", sbool[0], sbool[1], sbool[2], sbool[3], sbool[4]);
	printf("%d %d %d %d %d\n", snest[0].a[0], snest[0].a[1], snest[1].a[2], snest[1].a[3], snest[1].n);
	/* automatic: every kind of value, each evaluated once */
	struct bf ab[3] = { [0 ... 2] = mkbf() };
	for (int i = 0; i < 3; i++) printf("(%d %d %d %c)", ab[i].a, ab[i].b, ab[i].c, ab[i].d); printf(" calls %d\n", calls);
	struct bf ab2[3] = { [0 ... 2] = { next(), -next(), next() * 100, 'a' + next() } };
	for (int i = 0; i < 3; i++) printf("(%d %d %d %c)", ab2[i].a, ab2[i].b, ab2[i].c, ab2[i].d); printf(" calls %d\n", calls);
	double ad[4] = { [0 ... 2] = fnext(), fnext() };
	printf("%g %g %g %g calls %d\n", ad[0], ad[1], ad[2], ad[3], calls);
	float af[3] = { [0 ... 2] = next() };
	long double al[3] = { [0 ... 2] = fnext() };
	__int128 a128[3] = { [0 ... 2] = (__int128)next() << 70 };
	printf("%g %g %Lg %Lg %d %d calls %d\n", af[0], af[2], al[0], al[2], (int)(a128[0] >> 70), (int)(a128[2] >> 70), calls);
	union u au[3] = { [0 ... 2].i = next() };
	printf("%d %d %d calls %d\n", au[0].i, au[1].i, au[2].i, calls);
	struct w aw[2] = { [0 ... 1] = { 'a' + next(), fnext(), next(), next(), fnext(), &calls } };
	for (int i = 0; i < 2; i++) printf("%c %g %g %d %Lg %d\n", aw[i].tag, aw[i].d, aw[i].f, (int)aw[i].big, aw[i].ld, aw[i].p == &calls);
	printf("calls %d\n", calls);
	int x = 10;
	int ax[4] = { [0 ... 1] = x++, [2 ... 3] = x++ };
	printf("%d %d %d %d x %d\n", ax[0], ax[1], ax[2], ax[3], x);
	struct { int v[2]; } ay_[2] = { [0 ... 1] = { { x, x++ } } }; int (*ay)[2] = (int (*)[2])ay_;
	printf("%d %d %d %d x %d\n", ay[0][0], ay[0][1], ay[1][0], ay[1][1], x);
	int az[2][3] = { [0 ... 1][0 ... 1] = next(), next() };
	printf("%d %d %d %d %d %d calls %d\n", az[0][0], az[0][1], az[0][2], az[1][0], az[1][1], az[1][2], calls);
	int *ap[3] = { [0 ... 2] = &ax[next() % 4] };
	printf("%d %d calls %d\n", ap[0] == ap[2], (int)(ap[0] - ax), calls);
	_Bool abool[4] = { [0 ... 3] = next() };
	char ac[3][3] = { [0 ... 2][0 ... 1] = 'a' + next() % 20 };
	printf("%d%d %s %s calls %d\n", abool[0], abool[3], ac[0], ac[2], calls);
	struct { int a[4]; int n; } an[2] = { [0 ... 1] = { .a = { [1 ... 2] = next() }, .n = next() } };
	printf("%d %d %d %d %d %d calls %d\n", an[0].a[0], an[0].a[1], an[1].a[2], an[1].a[3], an[0].n, an[1].n, calls);
	int big[300] = { [0 ... 299] = next(), [100 ... 199] = next() };
	long sum = 0; for (int i = 0; i < 300; i++) sum += big[i];
	printf("%ld calls %d\n", sum, calls);
	int cl = ((int[3]){ [0 ... 2] = next() })[1] + ((struct bf[2]){ [0 ... 1] = mkbf() })[1].c;
	printf("%d calls %d\n", cl, calls);
	static int nested[2][2] = { [0 ... 1] = (int[2]){ 4, 5 } };
	int konst[2][3] = { [0 ... 1] = { 6, [2] = 7 } };
	printf("%d %d %d %d %d %d %d\n", nested[0][0], nested[0][1], nested[1][0], nested[1][1], konst[0][0], konst[1][1], konst[1][2]);
	return 0;
}
