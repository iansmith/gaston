/* Designator lists of any depth, mixing members and subscripts (C11 6.7.9). */
#include <stdio.h>

struct attr { union { long i[4]; long *p[2]; } u; long tail; };
struct inner { long v[3]; struct { long a, b; } pt[2]; };
struct outer { long head; struct inner in[2]; struct inner *link; };
struct limits { unsigned long lim[2]; int res; };

static const struct attr file_attr = { .u.i[2] = 7, .tail = 8 };
static long target = 5;
static struct attr file_ptr = { .u.p[1] = &target };
static struct outer file_outer = {
	.in[1].pt[1].b = 42,
	.in[0].v[1] = 1, 2,
	.in[1].v = { [2] = 9 },
	.head = 3,
};

static void show(const char *what, const struct outer *o)
{
	int i, j;
	long sum = 0;
	printf("%s head %ld", what, o->head);
	for (i = 0; i < 2; i++) {
		for (j = 0; j < 3; j++) sum = sum * 10 + o->in[i].v[j];
		for (j = 0; j < 2; j++) sum = sum * 100 + o->in[i].pt[j].a * 10 + o->in[i].pt[j].b;
	}
	printf(" sum %ld\n", sum);
}

static long assign(struct attr *a, long n, int recursive)
{
	*a = (struct attr){ .u.i[0] = recursive ? 1 : 0, .u.i[2] = n - 1 | (recursive ? 8 : 0) };
	return a->u.i[0] * 1000 + a->u.i[1] * 100 + a->u.i[2] * 10 + a->u.i[3] + a->tail;
}

static unsigned long limits(unsigned long cur, unsigned long max)
{
	struct limits l = {
		.lim[0] = cur < 100 ? cur : 100,
		.lim[1] = max < 100 ? max : 100,
		.res = 3,
	};
	return l.lim[0] * 10000 + l.lim[1] * 10 + l.res;
}

int main(void)
{
	struct attr a;
	int i, j;
	long grid[2][3] = { [1][2] = 6, [0][1] = 2, 3, 4 };
	struct outer o = { .in[1].v[0] = 1, 2, 3, { { 4, 5 }, 6, 7 }, .in[0].pt = { [1].b = 8 }, .head = 1 };

	printf("%ld %ld %ld\n", file_attr.u.i[2], file_attr.u.i[1], file_attr.tail);
	printf("%ld %d\n", *file_ptr.u.p[1], file_ptr.u.p[0] == 0);
	show("file", &file_outer);
	show("auto", &o);
	printf("%ld %ld\n", assign(&a, 6, 1), assign(&a, 3, 0));
	printf("%lu\n", limits(7, 200));
	for (i = 0; i < 2; i++)
		for (j = 0; j < 3; j++) printf("%ld ", grid[i][j]);
	printf("\n");
	return 0;
}
