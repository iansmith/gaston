/* "return;" in a function that returns a value, which C90 allows as long as
 * the caller does not use the value, and "return e;" in a function that
 * returns void, which gcc compiles by evaluating e. */
#include <stdio.h>

struct pair { int a, b; };

int calls;

/* a procedure in old C: no result type, no value */
reset(p)
int *p;
{
	*p = 0;
	calls++;
	return;
}

/* a value on one path only */
half(x)
{
	if (x & 1)
		return;
	return x / 2;
}

double scale(double *v, int n)
{
	if (n == 0)
		return;
	*v *= n;
	return *v;
}

struct pair swap(struct pair *p)
{
	struct pair r;
	if (p == 0)
		return;
	r.a = p->b;
	r.b = p->a;
	return r;
}

char *skip(char *s)
{
	while (*s == ' ')
		s++;
	if (*s == 0)
		return;
	return s;
}

/* the expression is evaluated, its value goes nowhere */
void bump(int *p) { return (*p)++; }

void say(const char *s) { return printf("%s\n", s); }

void longer(long *p) { return *p += 1000000000000L; }

void ratio(double *d) { return *d /= 4; }

struct pair made;

struct pair make(int a, int b)
{
	made.a = a;
	made.b = b;
	calls++;
	return made;
}

void build(int a, int b) { return make(a, b); }

void nothing(int *p) { return (void)(*p = 9); }

void chain(int *p) { return bump(p); }

int main(void)
{
	int n = 5;
	long l = 1;
	double d = 10;
	struct pair p = {1, 2}, q;

	reset(&n);
	half(3);
	scale(&d, 0);
	swap(0);
	skip("   ");
	printf("%d %d %d\n", n, half(8), calls);
	printf("%.1f %s\n", scale(&d, 3), skip("  x"));
	q = swap(&p);
	printf("%d %d\n", q.a, q.b);

	bump(&n);
	bump(&n);
	say("said");
	longer(&l);
	ratio(&d);
	build(3, 4);
	printf("%d %ld %.2f %d %d %d\n", n, l, d, made.a, made.b, calls);
	nothing(&n);
	chain(&n);
	printf("%d\n", n);
	return 0;
}
