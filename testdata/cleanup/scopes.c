/* __attribute__((cleanup)): every way out of a variable's scope calls the
   function with a pointer to the variable, newest first. */
#include <stdio.h>

static void note(int *p) { printf(" [%d]", *p); *p = -*p; }
static void name(const char **p) { printf(" [%s]", *p); }
static void twice(int (*p)[2]) { printf(" [%d,%d]", (*p)[0], (*p)[1]); }
static void rows(void *p) { printf(" [vla %d]", *(int *)p); }
struct pt { int x, y; };
static void pt(struct pt *p) { printf(" [pt %d %d]", p->x, p->y); }
typedef int counter;

#define C(f) __attribute__((cleanup(f)))
#define LINE(what) printf("%s:", what)
#define END printf("\n")

static void blocks(void)
{
	LINE("blocks");
	int a C(note) = 1;
	{
		int b C(note) = 2, plain = 9, c C(note) = 3;
		{
			counter d C(note) = 4;
			(void)plain;
		}
		printf(" inner-done");
	}
	const char *s C(name) = "outer";
	int pair[2] C(twice) = {5, 6};
	struct pt p C(pt) = {7, 8};
	printf(" body-done");
}

static void loops(void)
{
	LINE("loops");
	for (int i = 0; i < 3; i++) {
		int x C(note) = 10 + i;
		if (i == 1)
			continue;
		printf(" i=%d", i);
	}
	END;
	LINE("for-init");
	for (int i C(note) = 0, j C(note) = 100; i < 2; i++, j++)
		printf(" %d/%d", i, j);
	END;
	LINE("break");
	for (int i C(note) = 0; ; i++) {
		int x C(note) = 20 + i;
		{
			int y C(note) = 30 + i;
			if (i == 1)
				break;
		}
	}
	END;
	LINE("while");
	int n = 0;
	while (n < 5) {
		int x C(note) = 40 + n;
		n += 2;
		if (n == 4)
			continue;
		do {
			int y C(note) = 50 + n;
			if (n > 4)
				break;
		} while (0);
	}
	END;
	LINE("switch");
	for (int i = 0; i < 4; i++) {
		int x C(note) = 60 + i;
		switch (i) {
		case 0:
			continue;
		case 1: {
			int y C(note) = 70;
			break;
		}
		case 2:
			break;
		default: {
			int z C(note) = 80;
			goto out;
		}
		}
		printf(" after-switch");
	}
out:
	END;
}

static void gotos(void)
{
	int rounds = 0;
	LINE("gotos");
	int base C(note) = 1;
	{
		int a C(note) = 2;
		{
			int b C(note) = 3;
			if (rounds == 0)
				goto forward; /* leaves b and a */
		}
	}
forward:
	printf(" forward");
back:
	rounds++;
	int late C(note) = 10 + rounds;
	if (rounds < 3)
		goto back; /* leaves late: the label is in front of it */
	{
	again:;
		int c C(note) = 20 + rounds;
		{
			int d C(note) = 30 + rounds;
			if (rounds++ < 4)
				goto again; /* leaves d and c */
		}
	}
	if (rounds < 7) {
		rounds = 7;
		goto inside; /* enters the scope of e: nothing is called on the way */
	}
	{
		int e C(note) = 40;
	inside:
		e = 41;
		printf(" inside");
	}
	{
		int f C(note) = 50;
		{
			int g C(note) = 51;
			goto same; /* stays in the scope of f */
		}
	same:
		printf(" same");
	}
	printf(" end");
}

static void vlas(int n)
{
	LINE("vlas");
	for (int i = 1; i <= n; i++) {
		int a[i] C(rows);
		a[0] = i;
		int x C(note) = 90 + i;
		if (i == 2)
			continue;
		if (i == 3)
			break;
	}
}

static int depth;
static void unwind(int *p) { printf(" [depth %d]", *p); depth--; }

static void recurse(int n)
{
	int d C(unwind) = ++depth;
	if (n > 0)
		recurse(n - 1);
}

/* gcc compiles no code for what a condition with a known value excludes, and
   gaston does not either: nothing calls the cleanup of a variable in there,
   which this program does not define. The variables around such code keep
   theirs. */
void undefined(int *p);

static void excluded(int x)
{
	LINE("excluded");
	int before C(note) = 1;
	if (x && 0) {
		int never C(undefined) = 2;
		printf(" never %d", never);
	}
	while (x * 0) {
		int never C(undefined) = 3;
	}
	for (int i C(note) = 4; i && 0; i++) {
		int never C(undefined) = 5;
	}
	if (x || 1) {
		int taken C(note) = 6;
	} else {
		int never C(undefined) = 7;
	}
	{
		int around C(note) = 8;
		if (0) {
			int never C(undefined) = 9;
		}
		int v = (x && 0) ? ({ int never C(undefined) = 10; never; }) : 11;
		printf(" v=%d", v);
	}
	int after C(note) = 12;
	printf(" body-done");
}

int main(void)
{
	blocks(); END;
	excluded(1); END;
	loops();
	gotos(); END;
	vlas(3); END;
	LINE("recursion"); recurse(3); printf(" depth %d", depth); END;
	return 0;
}
