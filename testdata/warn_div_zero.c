/* -Wdiv-by-zero: gcc 13 warns where the divisor of / or % is an integer
   constant zero, and not where the division is not evaluated. Every line
   here has the warnings of gcc 13, or none: see TestDivByZeroWarning. */
#include <limits.h>
#include <stddef.h>
#define DIV(a, b) ((a) / (b))
#define ZERO 0
#define SAFE(a, b) ((b) ? (a) / (b) : 0)
#define SAFE2(a, b) ((b) == 0 ? 0 : (a) / (b))
#define LEN(a) (sizeof(a) / sizeof((a)[0]))
#define HAVE_X 0
#define SCALE (HAVE_X ? 100 / HAVE_X : 1)
struct s { int m; int k; char c[4]; int z[0]; };
struct t { int m; double d; };
enum { Z0 = 0, ONE };
static const int cz = 0;
int x, y, arr[3]; unsigned u; long l; double d; float fl; char c; _Bool b;
int *q; void *v; _Complex double z;
int f(int);
int g3(void);
unsigned long strlen(const char *);

double a8 = 1.0 / 0;
double a9 = 1 / 0.0;
int a2 = 0 ? 1 / 0 : 2;
int a3 = 1 ? 2 : 1 / 0;
int a5 = sizeof(1 / 0);
int a11 = 1 || 1 / 0;
struct t a13 = { .d = 2.0 / 0, .m = 0 ? 1 % 0 : 1 };
_Static_assert(1 || 1 / 0, "");
enum { E2 = 0 ? 1 / 0 : 2 };

void divisors(int p)
{
	y = x / 0;
	y = x % 0;
	y = 1 / 0;
	y = x / (1 - 1);
	y = x / 0L;
	y = x / 0u;
	y = x / '\0';
	y = x / Z0;
	y = x / cz;
	y = x / (int)0;
	y = x / (char)0;
	y = x / (int)0.0;
	d = x / 0.0;
	d = d / 0;
	y = x / (0, 0);
	y = x / sizeof(char[1]);
	y = x / (sizeof(int) - 4);
	x /= 0;
	x %= 0;
	y = sizeof(x / 0);
	y = _Alignof(x / 0);
	__typeof__(x / 0) t;
	if (0) y = x / 0;
	y = f(x / 0);
	y = x / !1;
	y = x / (0 ? 1 : 0);
	y = x / (b = 0);
	y = x / -0;
	y = x / ~-1;
	y = l / 0;
	y = u % 0u;
	y = c / 0;
	y = x / (0 && p);
	y = x / (1 >> 1);
	y = __builtin_constant_p(x / 0);
	y = __builtin_choose_expr(1, 2, x / 0);
	y = x / __builtin_offsetof(struct { int a; }, a);
	y = _Generic(0, int: 1, default: x / 0);
	y = _Generic(0, int: x / 0, default: 1);
	y = x / (int)0.5;
	y = x / 0 / 0;
	y = (x / 0) + (x % 0);
	y = 0 / 0;
	y = x / (ONE - 1);
	y = x / (long long)0;
	y = x / (_Bool)0;
	y = x / 0x0;
	y = x / (0);
	y = x / ((0));
	y = x / +0;
	y = (p, x / 0);
	for (; 0; x / 0);
	while (0) x / 0;
	y = x / (1 ? 0 : p);
	y = x / (0 ? p : 0);
	y = x / __builtin_constant_p(p);
	y = x / ((char *)0 - (char *)0);
	y = x / (long)(void *)0;
	y = x / (__extension__ 0);
	y = x / (_Alignof(char) - 1);
	y = x / __builtin_types_compatible_p(int, long);
	y = x / (int)0.0f;
	y = x / (1 == 2);
	y = x / (1 > 2);
	y = x / sizeof(struct {});
	y = x / L'\0';
	d = x / (0 ? 0.0 : 0);
	y = x / (unsigned char)256;
	y = x / (1 / 2);
	y = x / (0 / 0);
	d = d / (char)0;
	fl = 1.0f / 0;
	z = z / 0;
	y = x / (0.5 > 1);
	y = x / !0.5;
	y = x / !&x;
	y = x / (&x == 0);
	y = x / (int)!"a";
	y = x / (1 ? 0 : p++);
	y = x / (0 && p++);
	y = x / (1 ? (0, 0) : 0);
	y = x / sizeof(int[0]);
	y = x / (int)sizeof(int[0]);
	y = x / (ONE >> 1);
	y = x / (int)0x100000000;
	y = x / -(0u);
	y = x / (char)256;
	y = x / (0 ? 1 / 0 : 0);
	y = x / (__builtin_offsetof(struct s, m));
	y = x / (__builtin_offsetof(struct s, k) - 4);
	y = x / (_Bool)0.0;
	y = x / (int)(_Bool)0.5 - 1;
	y = sizeof(int[x / 0]);
	y = __builtin_offsetof(struct s2 { int m[4]; }, m[1 / 0]);
	y = __builtin_expect(x / 0, 1);
	y = (int)(x / 0);
	y = -(x / 0);
	q = &q[x / 0];
	y = q[1 / 0];
	y = __builtin_choose_expr(0, x / 0, 2);
	y = __builtin_types_compatible_p(__typeof__(x / 0), int);
	y = (__typeof__(x / 0))1;
	y = _Generic(x / 0, int: 1);
	y = __alignof__(x / 0);
	y = 1 / (p ? 0 : 1);
	y = 1 / (x = 0);
	y <<= 1 / 0;
	y = x / (int)0.9;
	y = x / (g3() * 0);
	y = x / (g3() && 0);
}

void conditions(int p)
{
	y = 1 ? 2 : x / 0;
	y = 0 ? x / 0 : 2;
	y = 0 ? 2 : x / 0;
	y = p ? 2 : x / 0;
	y = 0 && x / 0;
	y = 1 || x / 0;
	y = 1 && x / 0;
	y = 0 || x / 0;
	y = p && x / 0;
	y = 0 ? 1 ? x / 0 : 3 : 2;
	y = 1 ? 0 || x / 0 : 3;
	y = (p * 0) ? x / 0 : 1;
	y = (0 * p) ? x / 0 : 1;
	y = (p - p) ? x / 0 : 1;
	y = (x != x) ? x / 0 : 1;
	y = (char *)0 ? x / 0 : 1;
	y = (void *)1 ? 1 : x / 0;
	y = (int)0.5 ? x / 0 : 1;
	y = __builtin_constant_p(p) ? x / 0 : 1;
	y = __builtin_expect(0, 0) ? x / 0 : 1;
	y = __builtin_types_compatible_p(int, long) ? x / 0 : 1;
	y = __builtin_offsetof(struct s, m) ? x / 0 : 1;
	y = (__extension__ 0) ? x / 0 : 1;
	y = L'\0' ? x / 0 : 1;
	y = (0 ? 1 : 0) ? x / 0 : 1;
	y = (0 && 1) ? x / 0 : 1;
	y = (1 == 2) ? x / 0 : 1;
	y = sizeof(struct {}) ? x / 0 : 1;
	y = (_Bool)0 ? x / 0 : 1;
	y = (long)(void *)0 ? x / 0 : 1;
	y = (0 / 1) ? x / 0 : 1;
	y = 0x100000000 ? 1 : x / 0;
	y = (int)0x100000000 ? x / 0 : 1;
	y = ((void)0, 0) ? x / 0 : 1;
	y = !0.5 ? x / 0 : 1;
	y = sizeof(int[p]) == 0 ? x / 0 : 1;
	y = (1 - 1) ? x / 0 : 2;
	y = Z0 ? x / 0 : 2;
	y = (sizeof(int) == 4) ? 2 : x / 0;
	y = (void *)0 ? x / 0 : 2;
	y = !1 ? x / 0 : 1;
	y = cz ? x / 0 : 1;
	y = 0u ? x / 0 : 1;
	y = (0, 0) ? x / 0 : 1;
	y = (p && 0) ? x / 0 : 1;
	y = (1 - 1) && x / 0;
	y = Z0 && x / 0;
	y = !0 || x / 0;
	y = 2 || x / 0;
	y = (void *)0 && x / 0;
	y = cz && x / 0;
	y = 0 && (p ? x / 0 : x % 0);
	y = 1 || (x / 0 + f(x % 0));
	y = 0 && 1 && x / 0;
	y = 0 && 1 || x / 0;
	y = (0 && x / 0) || x % 0;
	y = 0 ? 1 : 0 ? x / 0 : 3;
	y = 0 ? 1 : 1 ? 3 : x / 0;
	y = 1 ? 1 : 1 ? x / 0 : x / 0;
	y = 0 ? ({ x / 0; }) : 1;
	y = 1 ?: x / 0;
	y = 0 ?: x / 0;
	y = p ?: x / 0;
	if (0 && x / 0);
	if (1 || x / 0);
	while (0 && x / 0);
	y = sizeof(int) == 4 ? 1 : x / (sizeof(int) - 4);
	y = sizeof(int) != 4 ? x / (sizeof(int) - 4) : 2;
	y = sizeof(int) != 4 && x / (sizeof(int) - 4);
	y = __builtin_constant_p(x) ? x / 0 : 1;
	y = __builtin_constant_p(3) ? 2 : x / 0;
	y = __builtin_expect(1, 1) || x / 0;
	y = __builtin_offsetof(struct s, c) ? x / 0 : 1;
	y = 'a' ? 1 : x / 0;
	y = -1 ? 1 : x / 0;
	y = ~0 ? 1 : x / 0;
	y = 1u << 31 ? 1 : x / 0;
	y = (1 ? 0 : 0) ? x / 0 : 1;
	y = 2 ?: x / 0;
	y = _Alignof(int) == 4 ? 1 : x / 0;
	y = sizeof(arr) / sizeof(arr[0]) == 3 ? 1 : x / 0;
	y = (0 || 0) ? x / 0 : 1;
	y = (1 && 0) ? x / 0 : 1;
	y = (2 > 1) ? 1 : x / 0;
	y = ((char)256) ? x / 0 : 1;
	y = (0 ? 1 : 2) > 1 ? 1 : x / 0;
	y = __builtin_choose_expr(1, 0, 1) ? x / 0 : 1;
	y = (__builtin_constant_p(x) && x / 0);
	y = __LINE__ == 0 ? x / 0 : 1;
	y = sizeof(long) > sizeof(int) ? 1 : x / 0;
	y = (unsigned char)-1 == 255 ? 1 : x / 0;
	y = (-1 < 0u) ? x / 0 : 1;
	y = (int)1.5 == 1 ? 1 : x / 0;
	y = 0 ? x / 0 : 0 ? x / 0 : 0 ? x / 0 : 3;
	y = __builtin_strlen("") ? x / 0 : 1;
	y = sizeof("") == 1 ? 1 : x / 0;
	y = ""[0] ? x / 0 : 1;
	y = "a"[1] ? x / 0 : 1;
	y = (enum { A, B })0 ? x / 0 : 1;
	y = __builtin_classify_type(1) == 1 ? 1 : x / 0;
	y = __alignof__(x) ? 1 : x / 0;
	y = __builtin_popcount(0) ? x / 0 : 1;
	y = __builtin_abs(0) ? x / 0 : 1;
	y = (x, 0) ? x / 0 : 1;
	y = sizeof(x) ? 1 : x / 0;
	y = sizeof(x++) ? 1 : x / 0;
}

void operands(int p)
{
	int a[x / 0];
	int b[1 / 0];
	v = (int (*)[x / 0])q;
	y = sizeof(int[1 / 0]);
	y = _Alignof(int[x / 0]);
	v = (int (*)[x / 0]){0};
	y = sizeof(int (*)[x / 0]);
	y = sizeof((int (*)[x / 0])q);
	y = sizeof(*(int (*)[x / 0])q);
	int (*c)[x / 0];
	typedef int T[x / 0];
	y = sizeof(T);
	y = 0 ? sizeof(int[x / 0]) : 1;
	y = 0 ? (long)(int (*)[x / 0])q : 1;
	y = 1 || (int (*)[x / 0])q;
	y = sizeof(__typeof__(x / 0)[x / 0]);
	y = DIV(x, ZERO);
	y = SAFE(x, 0);
	y = SAFE(x, ZERO);
	y = SAFE2(x, 0);
	y = SCALE;
	y = LEN(arr);
	y = x / (INT_MAX - INT_MAX);
	y = x / (int)offsetof(struct s, c);
	y = x / sizeof(((struct s *)0)->z);
	y = x % CHAR_BIT / (CHAR_BIT - 8);
	if (sizeof(int) != 4) y = x / (sizeof(int) - 4);
}

void initializers(int p)
{
	static double s2 = 1.0 / 0;
	int l1 = 1 / 0;
	int l2[2] = { p / 0, 1 ? 1 : p / 0 };
	struct s l3 = { p % 0, p / 0 };
	struct s l4 = (struct s){ p % 0, p / 0 };
	const int l5 = 1 / 0;
	static const double s4 = 1.0 / 0;
	static struct t s5 = { 1, 1.0 / 0 };
	for (int i = 1 / 0; i < 3; i++);
	__auto_type l6 = p / 0;
}

int statements(int p)
{
	if (p)
		return 1 % 0;
	switch (p) {
	case 1:
		p /= 0;
	}
	return statements(p / 0) + statements((p, 1) / 0);
}
