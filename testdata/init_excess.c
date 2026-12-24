// More values than the object has members: gcc warns for each, does not
// evaluate them and goes on with what follows, so a designator after them
// still applies.
#include <stdio.h>

static int calls;
static int f(int v) { calls++; return v; }

struct s { int a, b; };
union u { int a; char c; };
struct n { struct s in; int k; };
struct em {};
struct w { int a; struct em e; int b; };
struct x { int a; int z[0]; int b; };
struct y { int a; struct em e[2]; int b; };

int ga[2] = {1, 2, 3, 4};
struct s gs = {1, 2, 3};
int g2[2][2] = {{1, 2, 3}, {4}, {5, 6}};
union u gu = {1, 2};
union u gv = {.c = 'c', 2};
struct s gsa[1] = {{1, 2}, {3, 4}};
int gj[2] = {[1] = 1, 2, [0] = 7};
struct s gk = {.b = 1, 2, .a = 9};
struct n gn = {{1, 2, 3}, 4, 5};
struct n gm = {1, 2, 3, 4};
int g3[3] = {1, 2, 3, 4, [1] = 8};
char *gp[1] = {"a", "b"};
int gz[0] = {1};

// A member without members of its own takes one value all the same, and
// drops it.
struct w w1 = {1, 2, 3};
struct w w2 = {1, {}, 3};
struct x x1 = {1, 2, 3};
struct x x2 = {1, {}, 3};
struct x x3 = {1, {7, 8}, 3};
struct y y3 = {1, 2, 3};
struct y y4 = {1, 2, 3, 4};

int main(void) {
	int a[2] = {f(1), f(2), f(3), f(4)};
	printf("calls %d a %d %d\n", calls, a[0], a[1]);
	struct s s = {f(1), f(2), f(3)};
	printf("calls %d s %d %d\n", calls, s.a, s.b);
	int j[2] = {[1] = f(1), f(2), [0] = f(7)};
	printf("calls %d j %d %d\n", calls, j[0], j[1]);
	union u u = {f(1), f(2)};
	printf("calls %d u %d\n", calls, u.a);
	struct n n = {{f(1), f(2), f(3)}, f(4), f(5)};
	printf("calls %d n %d %d %d\n", calls, n.in.a, n.in.b, n.k);
	struct x x = {f(1), f(2), f(3)};
	printf("calls %d x %d %d\n", calls, x.a, x.b);
	int m[2][2] = {{f(1), f(2), f(3)}, {f(4)}, {f(5), f(6)}};
	printf("calls %d m %d %d %d %d\n", calls, m[0][0], m[0][1], m[1][0], m[1][1]);
	static struct s ss[1] = {{1, 2}, {3, 4}};
	printf("ss %d %d\n", ss[0].a, ss[0].b);
	struct s *lit = (struct s[1]){{5, 6}, {7, 8}};
	printf("lit %d %d\n", lit->a, lit->b);

	printf("ga %d %d gs %d %d g2 %d %d %d %d gu %d gv %c gsa %d %d\n", ga[0], ga[1], gs.a, gs.b,
		g2[0][0], g2[0][1], g2[1][0], g2[1][1], gu.a, gv.c, gsa[0].a, gsa[0].b);
	printf("gj %d %d gk %d %d gn %d %d %d gm %d %d %d g3 %d %d %d gp %s\n", gj[0], gj[1], gk.a, gk.b,
		gn.in.a, gn.in.b, gn.k, gm.in.a, gm.in.b, gm.k, g3[0], g3[1], g3[2], gp[0]);
	printf("sizes %zu %zu %zu %zu %zu\n", sizeof ga, sizeof g2, sizeof gsa, sizeof gp, sizeof gz);
	printf("w %d %d, %d %d x %d %d, %d %d, %d %d y %d %d, %d %d\n", w1.a, w1.b, w2.a, w2.b, x1.a, x1.b, x2.a, x2.b, x3.a, x3.b,
		y3.a, y3.b, y4.a, y4.b);
	return 0;
}
