/* The __builtin_* functions musl's sources and headers use, under the macros
   musl gives them. */
#define NAN       __builtin_nanf("")
#define INFINITY  __builtin_inff()
#define offsetof(type, member) __builtin_offsetof(type, member)
#define predict_true(x) __builtin_expect(!!(x), 1)
#define predict_false(x) __builtin_expect(x, 0)
#define alloca __builtin_alloca
void putl(long v);
void putd(double d);
typedef unsigned long size_t;
struct s { char a; long b; char c[3]; int d; };

double fma3(double x, double y, double z) { return __builtin_fma(x, y, z); }
float fma3f(float x, float y, float z) { return __builtin_fmaf(x, y, z); }

int fill(int n)
{
	char *p, *q;
	int i;
	p = alloca(n); q = alloca(n);
	for (i = 0; i < n; i++) { p[i] = 1; q[i] = 2; }
	return p[n - 1] * 10 + q[0];
}

int main(void)
{
	double a, big;
	float fa, fr;
	a = 1.0 + 1.0 / 1073741824;       /* 1 + 2^-30 */
	big = 1152921504606846976.0;      /* 2^60 */
	putd(fma3(a, a, -(a * a)) * big); /* the rounding error of a*a: 2^-60 */
	putd(fma3(2, 3, 4)); putd(fma3(1.5, -2, 0.25));
	putl(__builtin_fma(2, 3, 4) == 10);
	fa = 1.0f + 1.0f / 4096;
	fr = fma3f(fa, fa, -(1.0f + 1.0f / 2048));
	putd(fr * 16777216.0);            /* 2^-24 */
	putl(INFINITY > big); putl(-INFINITY < 0); putl(NAN != NAN); putl(NAN == NAN);
	putl(offsetof(struct s, b)); putl(offsetof(struct s, d));
	putl(predict_true(5)); putl(predict_false(7)); putl(predict_true(0));
	putl(fill(5)); putl(fill(100));
	return 0;
}
