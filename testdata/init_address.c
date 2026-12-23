/* Address constants in initializers of static objects (C11 6.6p9), and arrays
 * of function pointers. */
#include <stdio.h>
struct s { int a; long m; char t[4]; };
struct n { struct { int (*f)(int); long *p; } in; char *str; void *v; };
static int half(int x) { return x / 2; }
static int twice(int x) { return x * 2; }
long arr[4] = { 1, 2, 3, 4 };
struct s obj = { 1, 22, "abc" };
int (*g1)(int) = half;
int (*g2)(int) = &half;
long *ga = arr;
long *gb = &arr[2];
long *gc = arr + 3;
long *gd = 1 + arr;
long *ge = &obj.m;
char *gf = obj.t;
char *gg = "lit" + 1;
void *gh = (void *)half;
char *gi = (char *)&obj.m;
unsigned long gu = (unsigned long)arr;
struct n gn = { { half, arr + 1 }, "gn", (void *)&arr[3] };
struct n gna[2] = { { { twice, arr } }, { { &half, &arr[1] }, "two", obj.t } };
struct n *gnp = &gna[1];
int (*gt[3])(int) = { half, &twice };
static int check(const char *who, struct n *n) { return printf("%s %d %ld %s %d\n", who, n->in.f(10), *n->in.p, n->str ? n->str : "-", n->v != 0); }
int main(void)
{
	static int (*l1)(int) = half;
	static long *la = arr, *lc = arr + 3, *le = &obj.m;
	static char *lf = obj.t;
	static long own[2] = { 5, 6 };
	static long *lo = own + 1;
	static struct n ln = { { twice, own }, "ln", (void *)half };
	static int (*lt[3])(int) = { twice, half };
	int (*at[3])(int) = { twice, half };
	int i, guard = 99;
	struct n an = { { half, &own[1] }, "an" };
	printf("%d %d %ld %ld\n", g1(8), g2(6), *ga, *gb);
	printf("%ld %ld %ld %s %s\n", *gc, *gd, *ge, gf, gg);
	printf("%d %d %d\n", gh == (void *)half, *(long *)gi == 22, gu == (unsigned long)&arr[0]);
	check("gn", &gn); check("gna1", gnp);
	printf("%d ", l1(8));
	printf("%ld %ld %ld %s %ld\n", *la, *lc, *le, lf, *lo);
	check("ln", &ln); check("an", &an);
	printf("%d %d %d\n", gt[0](8), gt[1](8), gt[2] == 0);
	printf("%d %d %d\n", lt[0](8), lt[1](8), lt[2] == 0);
	for (i = 0; i < 2; i++) printf("%d ", at[i](8));
	at[2] = half; gt[2] = twice; 
	printf("%d %d %d %d\n", at[2](4), (*gt[2])(4), guard, (int)(sizeof gt / sizeof gt[0]));
	return 0;
}
