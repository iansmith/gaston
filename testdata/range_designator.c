/* GNU range designators, "[first ... last] = value": nested, overlapping, in
   static and automatic objects; what follows a range goes on behind its last
   element; the value is evaluated once. */
int printf(const char *, ...);
struct p { int x, y; };
struct q { int a[3]; struct p p; char s[4]; };
static int calls; static int next(void) { return ++calls * 10; }
static struct p mk(void) { calls++; return (struct p){ calls, -calls }; }
#define SHOW(a) do { printf("%-4s", #a); for (unsigned i_ = 0; i_ < sizeof a / sizeof a[0]; i_++) printf(" %d", a[i_]); printf("\n"); } while (0)
#define SHOWP(a) do { printf("%-4s", #a); for (unsigned i_ = 0; i_ < sizeof a / sizeof a[0]; i_++) printf(" (%d,%d)", a[i_].x, a[i_].y); printf("\n"); } while (0)
static const int t[4] = { 1, [1 ... 3] = 7 };
static int s1[6] = { [1 ... 3] = 7, 8 };
static int s2[] = { [2 ... 4] = 5, [0 ... 1] = 9, 3 };
static int s3[8] = { [0 ... 7] = 1, [2 ... 5] = 2, [3 ... 4] = 3, [4] = 4 };
static struct p s4[4] = { [0 ... 2] = 1, 2 };
static struct p s5[4] = { [0 ... 2] = { 1, 2 }, { 3 } };
static struct p s6[4] = { [1 ... 2].y = 5, 6 };
static int s7[3][4] = { [0 ... 1][1 ... 2] = 4, 5, [2] = { [0 ... 3] = 6 } };
static int s8[2][3] = { [0 ... 1] = { 1, [2] = 3 } };
static char s9[3][4] = { [0 ... 2] = "abc" };
static struct q s10 = { .a = { [0 ... 2] = 8 }, .p = { 1, 2 }, .s = { [0 ... 2] = 'x' } };
static struct q s11[3] = { [0 ... 2].a[1 ... 2] = 3, [1].p.y = 4 };
static int s12[] = { [0 ... 3] = 1, [1 ... 2] = 2 };
static unsigned char s13[300] = { [0 ... 255] = 0xff, ['a' ... 'z'] = 1, ['0' ... '9'] = 2 };
static int s14[5] = { [3 ... 3] = 1 };
enum { LO = 1, HI = 3 };
static long s15[5] = { [LO ... HI] = -1L };
static double s16[4] = { [0 ... 3] = 1.5, [1 ... 2] = 2 };
static const char *s17[4] = { [0 ... 3] = "none", [2] = "two" };
static struct p s18[3] = { [0 ... 2] = { .y = 9 } };
int main(void) {
	SHOW(t); SHOW(s1); SHOW(s2); SHOW(s3); SHOWP(s4); SHOWP(s5); SHOWP(s6);
	for (int i = 0; i < 3; i++) SHOW(s7[i]);
	SHOW(s8[0]); SHOW(s8[1]); printf("%s %s %s\n", s9[0], s9[1], s9[2]);
	SHOW(s10.a); printf("%d %d %d%d%d%d\n", s10.p.x, s10.p.y, s10.s[0], s10.s[1], s10.s[2], s10.s[3]);
	for (int i = 0; i < 3; i++) { SHOW(s11[i].a); printf("%d\n", s11[i].p.y); }
	SHOW(s12); SHOW(s14); printf("%d %d %d %d %d %d\n", s13[0], s13['a'], s13['z'], s13['5'], s13[255], s13[256]);
	printf("%ld %ld %ld %ld %ld\n", s15[0], s15[1], s15[2], s15[3], s15[4]);
	printf("%g %g %g %g\n", s16[0], s16[1], s16[2], s16[3]);
	printf("%s %s %s %s\n", s17[0], s17[1], s17[2], s17[3]); SHOWP(s18);
	printf("%d %d %d\n", (int)sizeof s2, (int)sizeof s12, (int)(sizeof (int[]){ [3 ... 9] = 1 }));
	/* automatic */
	int a1[6] = { [1 ... 3] = 7, 8 };
	int a2[] = { [2 ... 4] = 5, [0 ... 1] = 9, 3 };
	int n = 3;
	int a3[5] = { [0 ... 3] = n * 2, [4] = n };
	int a4[4] = { [0 ... 3] = next() };
	SHOW(a1); SHOW(a2); SHOW(a3); SHOW(a4); printf("calls %d\n", calls);
	int k = 0;
	int a5[4] = { [0 ... 2] = k++, k };
	SHOW(a5); printf("k %d\n", k);
	struct p a6[3] = { [0 ... 2] = mk() };
	SHOWP(a6); printf("calls %d\n", calls);
	struct p a7[4] = { [0 ... 2] = next(), 2 };
	SHOWP(a7); printf("calls %d\n", calls);
	struct p a8[3] = { [0 ... 1] = { next(), next() }, [2].x = next() };
	SHOWP(a8); printf("calls %d\n", calls);
	int a9[2][3] = { [0 ... 1][0 ... 2] = next() };
	SHOW(a9[0]); SHOW(a9[1]); printf("calls %d\n", calls);
	struct q a10 = { .a = { [0 ... 1] = next() }, .s = { [1 ... 2] = 'y' } };
	SHOW(a10.a); printf("%d%d%d%d calls %d\n", a10.s[0], a10.s[1], a10.s[2], a10.s[3], calls);
	int a11[4] = { [0 ... 3] = next(), [1 ... 2] = next() };
	SHOW(a11); printf("calls %d\n", calls);
	char a12[2][4] = { [0 ... 1] = "ab" };
	printf("%s %s\n", a12[0], a12[1]);
	int *a13 = (int[]){ [0 ... 2] = next(), 1 };
	printf("%d %d %d %d calls %d\n", a13[0], a13[1], a13[2], a13[3], calls);
	return 0;
}
