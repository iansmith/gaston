/* Initializers of static and automatic locals (C11 6.7.9). Elements are read
 * by name so that the checks do not depend on the stride of arrays. */
#include <stdio.h>

struct in { char c; long l; double d; };
struct out { int id; struct in in; char name[6]; struct in *ref; int tail; };
struct bits { unsigned a : 3; unsigned b : 5; int c; };
typedef int (*op_t)(int, int);
union u { long l; char s[8]; struct { char x, y; } p; };
struct anon { int kind; union { long num; char *str; }; struct { int lo, hi; }; };

static int calls;
static long next(void) { return ++calls; }
static int add(int a, int b) { return a + b; }
static struct in make(int c) { struct in r; r.c = c; r.l = c * 2; r.d = 0.5; return r; }

static int gi = 7;
static long garr[3] = { 10, 20, 30 };
static struct in gin = { 'g', 5, 1.25 };

static void show_in(const char *t, struct in *p) { printf("%s %d %ld %d\n", t, p->c, p->l, (int)(p->d * 100)); }
static void show_out(const char *t, struct out *p)
{
	printf("%s %d [%s] %d %d\n", t, p->id, p->name, p->ref != 0, p->tail);
	show_in(" in", &p->in);
}

static void static_scalars(void)
{
	static char c = 'x';
	static signed char sc = -3;
	static unsigned char uc = 200;
	static short sh = -300;
	static unsigned short us = 60000;
	static int i = -5;
	static unsigned u = 4000000000u;
	static long l = -1L << 40;
	static unsigned long ul = ~0ul;
	static float f = 1.5;
	static double d = 2.25;
	static double di = 3;
	static int fi = 3.9;
	static char *s = "str";
	static char *mid = "string" + 3;
	static int *pi = &gi;
	static long *pl = &garr[2];
	static long *pd = garr + 1;
	static double *pf = &gin.d;
	static int (*fp)(int, int) = add;
	static int (*fpa)(int, int) = &add;
	static int braces = { 12 };
	static int cond = sizeof(long) == 8 ? 1 + 2 * 3 : -1;
	static int logic = (1 && !0) + (0 || 2 > 1);
	static int narrow = (unsigned char)300;
	static int zero;
	printf("%d %d %d %d %d\n", c, sc, uc, sh, us);
	printf("%d %d %ld %d\n", i, u == 4000000000u, l, ul == ~0ul);
	printf("%d %d %d %d\n", (int)(f * 10), (int)(d * 100), (int)(di * 2), fi);
	printf("%s %s %d %ld %ld %d\n", s, mid, *pi, *pl, *pd, (int)(*pf * 100));
	printf("%d %d\n", fp(1, 2), fpa(3, 4));
	printf("%d %d %d %d %d\n", braces, cond, logic, narrow, zero);
	i++; f = f + 1; s = "changed";
	c++;
}

static void static_aggregates(void)
{
	static char s[4] = "ab";
	static char full[3] = "xyz";
	static char un[] = "unsized";
	static char list[] = { 'l', 'i', 's', 't', 0 };
	static char part[8] = { 'p', [3] = 'q', 'r' };
	static char bs[] = { "braced" };
	static long la[4] = { 1, 2 };
	static double da[3] = { 1, 2.5 };
	static char *names[] = { "zero", "one", [3] = "three" };
	static op_t fns[2] = { 0, add };
	static struct in a = { 'a', 11, 0.25 };
	static struct in b = { .d = 4, .c = 'b' };
	static struct out o = { 1, { 'c', 3, 0.5 }, "name", &gin, 9 };
	static struct out p = { .in.l = 44, .in.d = 2, 'n', 'm', .tail = 3, .ref = &a };
	static struct in arr[3] = { { 'x', 1 }, { .l = 2 }, 'z', 3, 0.75 };
	static struct in *self = &arr[2];
	static struct bits bf = { 5, 17, -2 };
	static union u v = { .p = { 'h', 'i' } };
	static struct anon an = { 1, .str = "anon", .hi = 6 };
	static char grid[2][3] = { "ab", { 'c', 'd' } };
	static int once = 1;

	printf("%s %c%c%c %s %d %s\n", s, full[0], full[1], full[2], un, (int)(&un[7] - un), list);
	printf("%d %d %d %d %d %s\n", part[0], part[1], part[3], part[4], part[5], bs);
	printf("%ld %ld %ld %ld\n", la[0], la[1], la[2], la[3]);
	printf("%d %d %d\n", (int)(da[0] * 10), (int)(da[1] * 10), (int)(da[2] * 10));
	printf("%s %s %d %s\n", names[0], names[1], names[2] == 0, names[3]);
	printf("%d %d\n", fns[0] == 0, fns[1](5, 6));
	show_in("a", &a);
	show_in("b", &b);
	show_out("o", &o);
	show_out("p", &p);
	printf("%d %ld\n", arr[0].c, arr[0].l);
	printf("%d %ld\n", arr[1].c, arr[1].l);
	printf("%d %ld %d\n", arr[2].c, arr[2].l, (int)(arr[2].d * 100));
	show_in("self", self);
	printf("%d %d %d\n", bf.a, bf.b, bf.c);
	printf("%c%c %d\n", v.s[0], v.s[1], v.s[2]);
	printf("%d %s %d %d\n", an.kind, an.str, an.lo, an.hi);
	printf("%c%c %c%c%d\n", grid[0][0], grid[0][1], grid[1][0], grid[1][1], grid[1][2]);
	if (once) { once = 0; s[0]++; a.l++; o.name[0] = 'N'; static_aggregates(); }
}

/* fill the stack with garbage so that missing zeroing shows */
static int dirty(void) { char junk[600]; int i, n = 0; for (i = 0; i < 600; i++) junk[i] = 0x55; for (i = 0; i < 600; i += 7) n += junk[i]; return n; }

static void autos(int x, char *str)
{
	char s[4] = "ab";
	char full[3] = "xyz";
	char un[] = "a longer string, not a multiple of 8";
	char list[] = { 'l', x, 's', 't', 0 };
	char part[8] = { 'p', [3] = x, 'r', [0] = 'P' };
	char big[400] = { 1, [399] = 2 };
	char bs[] = { "braced" };
	long la[4] = { x, next() };
	double da[3] = { x, 2.5 };
	float fa[2] = { 1.5, x };
	int ia[3] = { 2.9, 'c' };
	char *names[] = { "zero", str, [3] = "three" };
	op_t fns[2] = { 0, add };
	struct in a = { 'a', x, 0.25 };
	struct in b = { .d = x, .c = 'b' };
	struct in copy = a;
	struct in made = make('m');
	struct out o = { 1, { 'c', 3, 0.5 }, "name", &gin, x };
	struct out p = { .in.l = 44, .in.d = 2, 'n', 'm', .tail = 3, .ref = &a };
	struct out q = { 2, a, .tail = 5, .in.l = 77 };
	struct out r = { 3, make('k'), "sixsix", 0, 1 };
	struct in arr[2] = { { 'x', 1 }, 'z', x, 0.75 };
	struct bits bf = { x, 17, -2 };
	union u v = { .l = -1, .p.x = 'h', .p.y = 'i' };
	struct anon an = { 1, .str = str, .hi = x };
	struct in none = { 0 };
	struct in over = { .c = 1, .l = 2, .c = 3 };
	int braces = { x };
	char grid[2][3] = { "ab", { 'c', x } };
	int i, sum = 0;

	printf("%s %c%c%c [%s] %d %s\n", s, full[0], full[1], full[2], un, s[3], list);
	printf("%d %d %d %d %d %s\n", part[0], part[1], part[3], part[4], part[5], bs);
	for (i = 0; i < 400; i++) sum = sum * 3 % 1000 + big[i];
	printf("%d %d %d\n", big[0], big[399], sum);
	printf("%ld %ld %ld %ld\n", la[0], la[1], la[2], la[3]);
	printf("%d %d %d\n", (int)(da[0] * 10), (int)(da[1] * 10), (int)(da[2] * 10));
	printf("%d %d %d %d %d\n", (int)(fa[0] * 10), (int)(fa[1] * 10), ia[0], ia[1], ia[2]);
	printf("%s %s %d %s %d %d\n", names[0], names[1], names[2] == 0, names[3], fns[0] == 0, fns[1](5, 6));
	show_in("a", &a);
	show_in("b", &b);
	show_in("copy", &copy);
	show_in("made", &made);
	show_out("o", &o);
	show_out("p", &p);
	show_out("q", &q);
	printf("%d %d %c %d\n", r.id, r.in.c, r.name[5], r.tail);
	printf("%d %ld %d\n", arr[0].c, arr[0].l, (int)arr[0].d);
	printf("%d %ld %d\n", arr[1].c, arr[1].l, (int)(arr[1].d * 100));
	printf("%d %d %d\n", bf.a, bf.b, bf.c);
	printf("%c%c\n", v.s[0], v.s[1]);
	printf("%d %s %d %d\n", an.kind, an.str, an.lo, an.hi);
	show_in("none", &none);
	show_in("over", &over);
	printf("%d %c%c %c%d%d\n", braces, grid[0][0], grid[0][1], grid[1][0], grid[1][1], grid[1][2]);
}

int main(void)
{
	int i;
	static_scalars();
	static_scalars();
	static_aggregates();
	for (i = 3; i < 5; i++) { dirty(); autos(i, i == 3 ? "three" : "four"); }

	/* every iteration starts from the initializer again */
	for (i = 0; i < 2; i++) { char w[4] = "w"; long n[2] = { 5 }; w[0]++; n[1]++; printf("%s %ld\n", w, n[1]); }

	/* compound literals take the same initializers */
	show_in("lit", &(struct in){ .l = 8, 1.5 });
	printf("%s %ld\n", (char[]){ "chars" }, (long[3]){ 1, 2, 3 }[2]);
	printf("%d\n", *(int[]){ 42 });
	return 0;
}
