/* A compound literal lasts as long as its block: its address is kept while
   later statements of the block use storage of their own. */
#include <stdio.h>

struct node { int v; struct node *next; int pad[3]; };
struct big { long v[5]; };

static struct big bg(long x) { struct big b = { { x, x + 1, x * 2, -x, x * x } }; return b; }
static long sumb(struct big b) { return b.v[0] + b.v[1] * 3 + b.v[2] * 5 + b.v[3] * 7 + b.v[4]; }
static long walk(const struct node *n) { long s = 0; for (; n; n = n->next) s = s * 31 + n->v; return s; }
static long total(const int *p, int n) { long s = 0; while (n-- > 0) s = s * 7 + p[n]; return s; }

static long in_block(long x)
{
	long r = 0;
	{
		int *a = (int[]){ (int)x, 2, 3, (int)x * 4 };
		struct node *list = &(struct node){ 1, &(struct node){ 2, &(struct node){ (int)x, 0 } } };
		long *one = &(long){ x * 9 };
		struct big *b = &(struct big){ { x, 1, 2, 3, 4 } };
		/* Statements that want temporaries, struct temporaries and literals of their own. */
		r += sumb(bg(x)) + sumb(bg(x + 1)) * (x - 3) + total((int[]){ 9, 8, 7 }, 3);
		for (int i = 0; i < 5; i++) {
			int *inner = (int[]){ i, i * 2, i * 3 };
			r += sumb(bg(i)) ^ total(inner, 3) + walk(&(struct node){ i, list });
		}
		r = r * 3 + (x > 2 ? sumb(bg(r & 15)) : -sumb(bg(r & 7)));
		/* The first four are as they were. */
		r += total(a, 4) + walk(list) + *one + sumb(*b);
		a[1] += 5; list->next->v++; *one -= 1; b->v[4] = r & 0xff;
		r += sumb(bg(a[1])) + total(a, 4) * 2 + walk(list) * 3 + *one * 5 + sumb(*b) * 7;
	}
	return r;
}

/* In a loop: a new value each time round, the same until the block ends. */
static long in_loop(int n)
{
	long r = 0;
	const struct node *prev = 0;
	for (int i = 0; i < n; i++) {
		struct node *cur = &(struct node){ i * 3, 0 };
		int *w = (int[]){ i, i + 1 };
		r += sumb(bg(i)) + (prev ? 1 : 0);
		r ^= total((int[]){ i, 5, i }, 3) + sumb(bg(r & 3));
		r += cur->v * 11 + w[0] + w[1] * 13;
		prev = cur;
	}
	return r;
}

/* Under an if without braces of its own, and in the first clause of a for,
   whose block C ends earlier than the braces around do: gcc -O0 keeps them,
   and so does gaston. In a switch the literal is used inside its braces. */
static long loose(long x)
{
	int *p = 0;
	long r = 0;
	if (x > 0)
		p = (int[]){ (int)x, (int)x + 1, (int)x + 2 };
	switch (x & 1) {
		struct big *q;
	case 0:
		q = &(struct big){ { 1, 2, 3, 4, x } };
		r += sumb(bg(x)) * 3;
		goto both;
	default:
		q = &(struct big){ { x, 4, 3, 2, 1 } };
		r -= sumb(bg(x + 1));
	both:
		r += sumb(bg(x)) + sumb(*q) + total((int[]){ 7, 7 }, 2);
	}
	r += sumb(bg(x)) + sumb(bg(x * 2)) + total((int[]){ 1, 2, 3, 4, 5, 6 }, 6);
	for (int *f = (int[]){ 3, 2, 1 }, i = 0; i < 3; i++)
		r += f[i] * sumb(bg(i + x)) + total((int[]){ i, i }, 2);
	return r + (p ? total(p, 3) : -1);
}

/* As the value of a statement expression, and as an argument. */
static long values(long x)
{
	long r = ({ struct big t = (struct big){ { x, x, x, x, x } }; t.v[2] = 7; sumb(t); });
	r += sumb((struct big){ { 1, x, 1, x, 1 } }) + sumb(bg(3)) + walk(&(struct node){ (int)x, &(struct node){ 5, 0 } });
	r += ((struct big){ { x, 2, 3, 4, 5 } }).v[0] + ((int[]){ 4, 5, 6 })[x & 1] + (int){ 9 } + *&(long){ x * 2 };
	return r;
}

int main(void)
{
	printf("%ld %ld %ld\n", in_block(1), in_block(5), in_block(-40));
	printf("%ld %ld %ld\n", in_loop(0), in_loop(3), in_loop(50));
	printf("%ld %ld %ld\n", loose(0), loose(7), loose(-3));
	printf("%ld %ld %ld\n", values(1), values(5), values(-40));
	return 0;
}
