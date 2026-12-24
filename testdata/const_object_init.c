/* GNU C: the value of a const object in the initializer of a static one.
   gcc reads an object that is const, not volatile and has a constant
   initializer, and the members and elements that the initializer names. */
int printf(const char *, ...);

struct in {
	int c;
	short d[2];
};
struct s {
	int a;
	int b[3];
	struct in in;
	unsigned u : 3;
	int i : 3;
	_Bool f : 1;
	const char *name;
};
enum e { E0, E1, E2 };

/* scalars, with the conversion to the object's type */
const char a = 0x42;
const double b = (double)a;
const double c = a;
double d = 1 + (double)a;
const int cut = 1.75;
const _Bool truth = 5;
const unsigned char narrow = 300;
const float fl = 1.5;
const long double ld = 2.5L;
const enum e en = E2;
typedef const int CI;
CI ci = -7;
static const long sl = 1L << 40;
int from[] = {a, cut, truth, narrow, ci, en, a + ci, -a, !a, ~ci, a << 2, a > ci, a ? ci : 2, ci && a, (int)fl, (int)(fl * 2), (int)ld};
long froml = sl + 1;
double fromd[] = {b, c, fl, fl + ld, (double)a / 4};

/* chains */
const int c1 = 3;
const int c2 = c1 * c1 + 1;
const int c3 = c2 - c1;
int chain = c3 * 2;

/* pointers */
int obj[4];
int *const cp = &obj[1];
int *q = cp;
int *q2 = cp + 2;
const char *const str = "text";
const char *str2 = str;
const char *str3 = str + 2;
int same = str == str;
int (*const fp)(const char *, ...) = printf;
int (*fp2)(const char *, ...) = fp;

/* members and elements */
const struct s v = {1, {2, 3, 4}, {5, {6, 7}}, 9, 9, 1, "name"};
const int arr[4] = {10, 20, [3] = 40};
const int grid[2][2] = {{1, 2}, {3, 4}};
const char text[] = "abc";
const struct in ins[2] = {{1, {2, 3}}, {4, {5, 6}}};
const int runs[6] = {[1 ... 4] = 7, [3] = 9};
int parts[] = {v.a, v.b[0], v.b[2], v.in.c, v.in.d[1], v.u, v.i, v.f, (&v)->a, (*&v).b[1], *&ci,
	arr[0], arr[1], arr[3], 1[arr], grid[1][0], grid[0][1], text[0], text[2], ins[1].c, ins[1].d[1], ins[0].d[0],
	runs[1], runs[3], runs[4], arr[c1], arr[1] + v.a};
const char *pname = v.name;
struct in copy = v.in;
struct in copies[3] = {ins[1], v.in, [2] = ins[0]};
struct s whole = v;
struct in filled[4] = {[1 ... 2] = ins[1]};
const struct s again = v;
int through = again.in.d[0];

/* bit-fields keep the bits of their width; char is unsigned here */
const struct {
	int i : 3;
	int j : 3;
	unsigned u : 5;
	_Bool b : 1;
	enum e en : 2;
	long long w : 40;
	signed char sc : 4;
} bf = {7, 4, 37, 1, E2, -5, 9};
int bits[] = {bf.i, bf.j, bf.u, bf.b, bf.en, bf.sc};
long long wide = bf.w;
const char ch = 200;
const signed char sch = 200;
const unsigned short ush = 70000;
int chars[] = {ch, sch, ush};
const __int128 big = ((__int128)1 << 100) + 5;
__int128 big2 = big;
long long bighi = big >> 64;
const int neg = -3;
unsigned long ext = neg;

/* a union: the member that was initialized */
union u {
	int i;
	float f;
};
const union u un = {.f = 2.5f};
float unf = un.f;

static int labels(void) {
	static void *const p = &&l;
	static void *q = p;
	static const int k = 3;
	static int arr[] = {k, k * k};
	goto *q;
l:
	return q == p ? arr[1] : -1;
}

static int locals(void) {
	static const double k = (double)a;
	static const double l = a;
	static const double m = 1 + (double)a;
	static const int n = c2;
	static int sum = n + c1;
	const int au = 11;
	const struct in aus = {12, {13, 14}};
	const int aua[2] = {15, 16};
	static int fromauto[] = {au, au + 1, aus.c, aus.d[1], aua[1]};
	{
		static int inner = au * 2;
		sum += inner;
	}
	return (int)(k + l + m) + sum + fromauto[0] + fromauto[1] + fromauto[2] + fromauto[3] + fromauto[4];
}

int main(void) {
	unsigned i;
	for (i = 0; i < sizeof from / sizeof from[0]; i++)
		printf("%d ", from[i]);
	printf("%ld\n", froml);
	for (i = 0; i < sizeof fromd / sizeof fromd[0]; i++)
		printf("%g ", fromd[i]);
	printf("%g %g %d\n", d, b + c, chain);
	printf("%d %d %s %s %d %d %d\n", (int)(q - obj), (int)(q2 - obj), str2, str3, str2 == str, same, fp2 == printf);
	for (i = 0; i < sizeof parts / sizeof parts[0]; i++)
		printf("%d ", parts[i]);
	printf("%s\n", pname);
	printf("%d %d %d | %d %d %d %d %d %d %d %d %d\n", copy.c, copy.d[0], copy.d[1], copies[0].c, copies[0].d[1], copies[1].c,
		copies[1].d[0], copies[2].c, copies[2].d[1], whole.a, whole.b[2], whole.in.d[1]);
	printf("%d %d %d %s | %d %d %d %d | %d %g\n", whole.u, whole.i, whole.f, whole.name, filled[0].c, filled[1].c, filled[2].d[1], filled[3].c,
		through, unf);
	for (i = 0; i < sizeof bits / sizeof bits[0]; i++)
		printf("%d ", bits[i]);
	printf("%lld | %d %d %d | %lld %lld %d %lu\n", wide, chars[0], chars[1], chars[2], (long long)(big2 >> 64), bighi, (int)big2, ext);
	printf("%d %d\n", locals(), labels());
	return 0;
}
