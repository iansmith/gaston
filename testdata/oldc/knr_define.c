/* Old-style function definitions (C11 6.9.1p6): an identifier list, then the
   declarations of the parameters in any order. A parameter without a
   declaration is an int. */
#include <stdio.h>

struct pt { int x, y; };

int add(a, b) int a; int b; { return a + b; }
int both(a, b) int a, b; { return a * 10 + b; }
int dflt(a, b) { return a * b; }
int some(a, b, c) long c; char *a; { return a[0] + b + (int)c; }
int order(a, b, c) char *c; double b; int a; { return a + (int)b + c[0]; }
int reg(a) register int a; { return a + 1; }
int arr(a, n) int a[]; int n; { int s = 0; while (n--) s += a[n]; return s; }
int arr2(a) int a[4]; { return sizeof a == sizeof(int *); }
int rows(m, n) int m[][2]; int n; { return m[n][0] + m[n][1]; }
int fn(f, x) int f(); int x; { return f(x, x); }
int fnp(f, x) int (*f)(); int x; { return (*f)(x, 1); }
int st(p, q) struct pt p; struct pt *q; { p.x++; return p.x + q->y; }
struct pt mk(x, y) int x, y; { struct pt p; p.x = x; p.y = y; return p; }
long wide(a, b) long a; unsigned long b; { return a + (long)(b >> 60); }
char *str(s, i) char *s; int i; { return s + i; }
void none() { puts("none"); }
int cq(a) const int a; { return a + 1; }
int rec(n) int n; { return n <= 1 ? 1 : n * rec(n - 1); }
static int stat(a) int a; { return -a; }
int (*sel(which))() int which; { return which ? add : both; }
int modify(a) int a; { int *p = &a; *p += 5; a *= 2; return a; }
int many(a, b, c, d, e, f, g, h, i, j) int a, b, c, d, e, f, g, h, i, j;
{
	return a + b + c + d + e + f + g + h + i + j;
}

int main()
{
	int v[3] = {1, 2, 3};
	int m[2][2] = {{1, 2}, {30, 40}};
	struct pt p = {10, 20}, q;
	printf("%d %d %d\n", add(2, 3), both(4, 5), dflt(6, 7));
	printf("%d\n", some("A", 2, 3L));
	printf("%d\n", order(1, 2.9, "A"));
	printf("%d\n", reg(41));
	printf("%d %d %d\n", arr(v, 3), arr2(v), rows(m, 1));
	printf("%d %d\n", fn(add, 21), fnp(both, 4));
	printf("%d %d\n", st(p, &p), p.x);
	q = mk(7, 8);
	printf("%d %d\n", q.x, q.y);
	printf("%ld\n", wide(-5L, 0xf000000000000000UL));
	printf("%s\n", str("hello", 3));
	none();
	printf("%d %d %d\n", cq(1), rec(5), stat(9));
	printf("%d %d\n", sel(0)(1, 2), sel(1)(1, 2));
	printf("%d\n", modify(1));
	printf("%d\n", many(1, 2, 3, 4, 5, 6, 7, 8, 9, 10));
	return 0;
}
