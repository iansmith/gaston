/* Struct and union values: assignment through every kind of lvalue, and
 * member access on every kind of struct expression. */
#include <stdio.h>

struct s { long a, b, c; };
struct w { long h; struct s in; struct s arr[2]; };
union u { long l; long pair[2]; };

static struct s g = { 1, 2, 3 };
static struct s garr[3];

static struct s mk(long n)
{
	struct s r;
	r.a = n; r.b = n + 1; r.c = n + 2;
	return r;
}
static struct s *next(struct s **p) { return (*p)++; }
static long sum(struct s *p) { return p->a * 100 + p->b * 10 + p->c; }
static long val(struct s v) { return v.a * 100 + v.b * 10 + v.c; }
static struct s pick(int c, struct s *p, struct s *q) { return c ? *p : *q; }
static void set(struct s *p, long n) { *p = (struct s){ .b = n, .a = p->c }; }

int main(void)
{
	struct s x = { 4, 5, 6 }, y = { 7, 8, 9 }, z = { 0, 0, 0 };
	struct s *p = &x, *q = &y;
	struct w w, *pw = &w;
	struct s arr[3];
	union u u, v, *pu = &v;
	long i = 1;

	*p = *q;		printf("%ld\n", sum(&x));
	*p = g;			printf("%ld\n", sum(&x));
	z = *q;			printf("%ld\n", sum(&z));
	*p = mk(2);		printf("%ld\n", sum(&x));
	set(p, 5);		printf("%ld\n", sum(&x));
	pw->in = *q;		printf("%ld\n", sum(&w.in));
	pw->in = mk(3);		printf("%ld\n", sum(&w.in));
	w.in = (struct s){ 1, 1, 1 };	printf("%ld\n", sum(&w.in));
	*q = pw->in;		printf("%ld\n", sum(&y));

	arr[0] = mk(0);
	arr[i] = g;
	arr[2] = mk(6);
	printf("%ld%ld%ld %ld %ld\n", arr[0].a, arr[0].b, arr[0].c, arr[1].b, arr[2].c);
	garr[i + 1] = arr[2];
	printf("%ld %ld\n", garr[2].a, garr[1].c);
	*p = arr[i];		printf("%ld\n", sum(&x));
	pw->arr[i] = arr[2];	printf("%ld %ld\n", w.arr[1].a, w.arr[1].c);

	*q = mk(5);
	z = i ? *p : *q;	printf("%ld\n", sum(&z));
	z = pick(0, p, q);	printf("%ld\n", sum(&z));
	z = x = y;		printf("%ld %ld\n", sum(&z), sum(&x));
	z = (i++, arr[2]);	printf("%ld %ld\n", sum(&z), i);

	printf("%ld\n", val(*q));
	printf("%ld\n", val(arr[1]));
	printf("%ld\n", val(i ? arr[1] : *q));
	printf("%ld %ld\n", (*q).b, (i ? *q : *p).c);
	printf("%ld %ld\n", mk(7).b, (i++, *q).a);
	printf("%ld %ld\n", (x = *q).c, i);
	printf("%ld\n", (*next(&p)).b);
	printf("%d\n", p == &x + 1);

	u.pair[0] = 3; u.pair[1] = 4;
	*pu = u;		printf("%ld %ld\n", v.l, v.pair[1]);
	return 0;
}
