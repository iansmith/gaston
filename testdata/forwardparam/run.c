#include <stdio.h>
#include <stdarg.h>

/* the example of gcc's manual, and more than one of them */
static int tester(int len; char data[len][len], int len) { return sizeof data[0] + data[1][0] + data[len - 1][len - 1]; }
static long two(int n, short m; int n, int a[n][m], short m) { return (long)sizeof a[0] + a[n - 1][m - 1]; }
static long apart(int n; int m; int (*a)[n][m], int m, int n) { return (long)sizeof *a * 100 + (*a)[1][0]; }
/* a file-scope n is not meant */
static int n = 7;
static int hides(int n; int a[n][n], int n) { return sizeof a[0] / sizeof(int); }
/* one that has a type of run-time size itself */
static long chain(int n, int b[n][n]; char c[sizeof b[0]][2], int n, int b[n][n]) { return (long)sizeof c[0] + sizeof b[0] + b[1][1] + c[1][1]; }
static long evaluated(int *calls, int n; char a[(*calls)++ + n][n], int n, int *calls) { return sizeof a[0]; }
static int variadic(int n; int a[n], int n, ...)
{
	va_list ap;
	va_start(ap, n);
	int sum = a[n - 1];
	for (int i = 0; i < n; i++)
		sum += va_arg(ap, int);
	va_end(ap);
	return sum;
}
struct p { int x, y; };
static int aggregate(struct p s; int a[sizeof s], double d, struct p s, float f) { return a[0] + s.x * 10 + s.y * 100 + (int)(d * 1000) + (int)(f * 10000); }
static int twice(int n; int n; int a[n], int n) { return a[n - 1]; }
/* typedef names as parameters */
typedef int T, U;
static int reuse(int T, int U, int a[T][U]) { return sizeof a[0] * T + U; }
static int forward(int T; int a[T][T], int T) { return sizeof a[0] * T; }
static int inner(int (*f)(int T, int a[T]), T x) { T y = x; return f(y, &y); }
static int first(int k, int *a) { return a[0] * k; }
static int (*choose(int T))(int, int *) { return T ? first : 0; }
static int old(a, b) int a; T b; { T c = a - b; return c; }

int main(void)
{
	char c[3][3] = { { 1 }, { 40 }, { 0, 0, 5 } };
	int a[2][3] = { { 1, 2, 3 }, { 4, 5, 6 } }, b[2][2] = { { 1, 2 }, { 3, 4 } }, calls = 0;
	char d[8][2] = { { 0 }, { 0, 9 } };
	printf("%d %ld %ld %d\n", tester(c, 3), two(2, a, 3), apart(&a, 3, 2), hides(b, 2));
	printf("%ld %ld", chain(d, 2, b), evaluated(d, 2, &calls));
	printf(" %d %d %d %d\n", calls, variadic(a[0], 3, 10, 20, 30), aggregate(a[0], 1.0, (struct p){ 2, 3 }, 2.0f), twice(a[1], 2));
	printf("%d %d %d %d %d %d\n", reuse(2, 3, a), forward(b, 2), inner(first, 6), choose(1)(3, a[1]), old(9, 4), n);
	int nested(int k; int v[k], int k) { return v[k - 1] + sizeof(int[k]); }
	int (*p)(int k; int v[k], int k) = nested;
	T last = p(a[1], 3);
	printf("%d\n", last);
	return 0;
}
