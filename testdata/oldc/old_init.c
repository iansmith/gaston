/* The designated initializers that GNU C had before C99: "member: value" and
 * "[index] value". gcc still takes them, and says so only when pedantic. */
#include <stdio.h>

typedef int T;

struct in { int x, y; };
struct s { int a; char b; struct in in; int arr[3]; int T; };
union u { double d; int i[2]; long l; };

struct s g = { b: 'B', a: 1, in: { y: 3 }, arr: { [1] 5 }, T: 9 };
union u gu = { l: 77 };
int table[6] = { [1] 10, [3] 30, 31, [0] 5 };
int grid[2][3] = { [1] { 4, 5, 6 } };
struct in pairs[] = { [2] { x: 1 }, [0] { y: 2, x: 3 } };
char *names[] = { [1] "one", [0] "zero" };

static int sum(struct in v) { return v.x * 10 + v.y; }

int main(void)
{
	int n = 4;
	struct s l = { a: n, in: { x: n + 1 }, arr: { [2] n * 2 } };
	/* mixed with the C99 forms, and with what follows a designated element */
	struct s m = { a: 1, .b = 'm', in: { 7, 8 }, 2, 3 };
	int local[] = { [2] 3, [0] n };

	printf("%d %c %d %d %d %d %d %d\n", g.a, g.b, g.in.x, g.in.y, g.arr[0], g.arr[1], g.arr[2], g.T);
	printf("%ld\n", gu.l);
	printf("%d %d %d %d %d %d\n", table[0], table[1], table[2], table[3], table[4], table[5]);
	printf("%d %d %d %d\n", grid[0][0], grid[1][0], grid[1][1], grid[1][2]);
	printf("%d %d %d %d\n", (int)(sizeof pairs / sizeof pairs[0]), sum(pairs[0]), sum(pairs[1]), sum(pairs[2]));
	printf("%s %s\n", names[0], names[1]);
	printf("%d %d %d %d %d\n", l.a, l.b, l.in.x, l.in.y, l.arr[2]);
	printf("%d %c %d %d %d %d %d\n", m.a, m.b, m.in.x, m.in.y, m.arr[0], m.arr[1], m.arr[2]);
	printf("%d %d %d %d\n", (int)(sizeof local / sizeof local[0]), local[0], local[1], local[2]);
	printf("%d\n", sum((struct in){ y: 2, x: 4 }) + ((int [3]){ [1] 7 })[1]);
	return 0;
}
