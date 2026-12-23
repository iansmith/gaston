/* Block scope of struct and union tags, typedef names and enumeration
 * constants, and typedef names redeclared as ordinary identifiers (C11 6.2.1,
 * 6.2.3, 6.7.2.3). */
#include <stdio.h>

struct s { long a; long b; };
typedef long T;
typedef struct node { struct node *next; long T; long v; } node;
enum { N = 3 };

static long sibling_tags(void)
{
	long r = 0;
	{
		struct s { long x, y, z; };
		struct s v;
		v.x = 1; v.y = 2; v.z = 3;
		r += v.x + v.y * 10 + v.z * 100;
	}
	{
		struct s { char c; };
		struct s v;
		v.c = 'A';
		r += v.c * 1000;
	}
	{
		struct s v;
		v.a = 4; v.b = 5;
		r += v.a + v.b;
	}
	return r;
}

static long nested_tags(void)
{
	struct s outer;
	outer.a = 7; outer.b = 8;
	{
		union s { long whole; char c; };
		union s in;
		in.whole = 0x4142;
		outer.a += in.c;
		{
			struct s { long only; } deep;
			deep.only = 1000;
			outer.b += deep.only;
		}
		in.whole = 1;
		outer.a += in.whole;
	}
	{
		struct s again;
		again.a = outer.a; again.b = outer.b;
		return again.a * 10000 + again.b;
	}
}

/* "struct s;" declares a new tag; a reference before the definition is to it. */
static long forward_tag(void)
{
	struct s;
	struct user { struct s *p; long n; };
	struct s { long q; struct user *back; };
	struct s v;
	struct user u;
	v.q = 11; v.back = &u;
	u.p = &v; u.n = 5;
	return u.p->q * 10 + v.back->n;
}

/* A tag first mentioned in a block, completed further on. */
static long late_tag(void)
{
	struct late *p;
	struct late { long a, b; };
	struct late v;
	v.a = 1; v.b = 2;
	p = &v;
	return p->a * 10 + p->b;
}

static long inner_typedef(void)
{
	T a = 5;
	long r = a;
	{
		typedef char *T;
		T p = "xyz";
		r += p[1];
		{
			typedef struct { long l, m; } T;
			T t;
			t.l = 3; t.m = 4;
			r += t.l * t.m * 1000;
		}
		p = p + 1;
		r += *p;
	}
	{ typedef int T; }
	{
		T b = 1L << 40;
		r += b >> 38;
	}
	return r;
}

static long shadowed(long n)
{
	long r = 0;
	{
		long T = 6;
		r = T * n;
		{ long k = T + 1; r += (T) - k; }
	}
	{
		long x = 1, T = 2;
		r += T * x;
	}
	for (int T = 0; T < 3; T++)
		r += T;
	{
		long *node = &r;
		*node += 1;
	}
	return r + (T)1.9 + (long)sizeof(node) / 8;
}

/* The scope of a declaration in a for statement is that statement, whatever
 * its body ends in. */
static long for_scopes(long n)
{
	long r = 0;
	{
		for (int T = 0; T < 4; T++)
			for (int node = 0; node < T; node++)
				if (node > 0) r += T;
	}
	T a = r;
	for (long T = 2; T; T--)
		if (T > n) r += 100;
		else r += 10;
	T b = r;
	for (long *T = 0, i = 0; i < 2; i++)
		if (!T) r += 1;
	{
		T c = a;
		for (long T = 0; T < 3; T++) { struct s { long i; } v; v.i = T; r += v.i; }
		struct s w;
		w.b = 5;
		return r * 1000 + c * 10 + b + w.b;
	}
}

/* A declaration right after a loop that ends in an if without an else. */
static long after_for(long n)
{
	long r = 0;
	for (int T = 0; T < 3; T++)
		for (int node = 0; node < 2; node++)
			if (T > node) r += T;
	T x = r;
	for (int T = 0; T < 3; T++)
		if (T == n) { r += T; }
	T y = r;
	for (int T = 0; T < 3; T++)
		do if (T == n) r += T; while (T > 5);
	node z;
	z.v = r;
	return x * 100 + y * 10 + z.v;
}

static long three(long n) { return n * 3; }

static long function_pointer(void)
{
	long (*T)(long) = three;
	return T(for_scopes(1)) + (T == three);
}

static long param(long T, char *node)
{
	return T * 2 + node[0];
}

static long T_member(void)
{
	node n, m;
	n.T = 9; n.v = 1; n.next = &m;
	m.T = 5; m.v = 2; m.next = &n;
	return n.next->T + m.next->T * 10;
}

static long self_named(void)
{
	T T = 12;
	T = T + 1;
	return T;
}

static long enums(void)
{
	long a[N];
	long r = 0;
	int i;
	{
		enum { N = 5, M };
		char b[N];
		r += N * 10 + M;
		for (i = 0; i < N; i++) b[i] = i;
		r += b[N - 1];
	}
	for (i = 0; i < N; i++) a[i] = i;
	return r * 100 + N * 10 + a[N - 1];
}

static long attributes(void)
{
	struct s { char a; char b; } __attribute__((packed));
	struct s v;
	v.a = 1; v.b = 2;
	return v.a * 10 + v.b;
}

static long local_typedef_tag(void)
{
	typedef struct pair { long x, y; } pair;
	typedef pair *pairp;
	pair p;
	pairp q = &p;
	struct pair *r = q;
	q->x = 3; q->y = 4;
	return r->x * 10 + r->y;
}

T after = 77;
struct s tail = { 1, 2 };

int main(void)
{
	printf("sibling %ld\n", sibling_tags());
	printf("nested %ld\n", nested_tags());
	printf("forward %ld\n", forward_tag());
	printf("late %ld\n", late_tag());
	printf("typedef %ld\n", inner_typedef());
	printf("shadowed %ld\n", shadowed(7));
	printf("for %ld\n", for_scopes(1));
	printf("after %ld\n", after_for(1));
	printf("pointer %ld\n", function_pointer());
	printf("param %ld\n", param(4, "a"));
	printf("member %ld\n", T_member());
	printf("self %ld\n", self_named());
	printf("enums %ld\n", enums());
	printf("attributes %ld\n", attributes());
	printf("pair %ld\n", local_typedef_tag());
	printf("file %ld %ld\n", after, tail.b);
	return 0;
}
