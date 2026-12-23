/* Scope of identifiers declared in blocks (C11 6.2.1). */
#include <stdio.h>

static int twice(int x) { return 2 * x; }
static int thrice(int x) { return 3 * x; }

int g = 100;
char garr[4] = "gst";
static int later(void);

static int use_g(void) { return g; }

static int param_shadow(int p, char *s)
{
	int before = p;
	{
		int p = 7;
		long s = 40;
		p += 1;
		s += p;
		before += (int)s;
	}
	return before * 100 + p + (s[0] == 'q');
}

static int global_shadow(void)
{
	int r = g;		/* the global: the local is not declared yet */
	int g = 5;
	g++;
	{
		extern int g;	/* the global again */
		g += 1;
		r += g;
	}
	return r * 10 + g;
}

static int counter(int which)
{
	if (which) {
		static int n = 10;
		return n++;
	} else {
		static int n = 20;
		return n++;
	}
}

static int func_shadow(void)
{
	int r = twice(4);
	{
		int (*twice)(int) = thrice;
		r = r * 100 + twice(4);
	}
	return r * 100 + twice(5);
}

static int in_switch(int v)
{
	int t = 1;
	switch (v) {
	case 0: {
		int t = 50;
		t++;
		v = t;
		break;
	}
	case 1: {
		char t = 'c';
		v = t + 1;
		break;
	}
	default:
		t++;
		v = t;
	}
	return v * 10 + t;
}

int main(void)
{
	int x = 1, i = 77, sum = 0;
	char buf[4];
	enum { E = 3 };

	{ int x = 2; x++; printf("%d\n", x); { int x = 30; x++; printf("%d\n", x); } printf("%d\n", x); }
	printf("%d\n", x);

	/* siblings of different type and size */
	{ char v[8]; v[0] = 'a'; v[7] = 'h'; printf("%c%c\n", v[0], v[7]); }
	{ double v = 2.5; printf("%d\n", (int)(v * 2)); }
	{ long v[3]; v[0] = 1; v[2] = 9; printf("%ld\n", v[0] + v[2]); }
	{ struct { char c; long l; } v; v.c = 'z'; v.l = 12; printf("%c%ld\n", v.c, v.l); }

	/* for has a scope of its own, and its body a nested one */
	for (int i = 0; i < 3; i++) { int i = 10; sum += i; }
	for (int i = 0, x = 5; i < x; i++, x--) sum += 100;
	for (int i = 0; i < 2; i++) for (int i = 0; i < 2; i++) sum += 1000;
	printf("%d %d %d\n", sum, i, x);

	/* the scope starts at the end of the declarator, before the initializer */
	{ long x = sizeof x; printf("%ld\n", x); }
	{ int y = x + 1; int x = y + 1; printf("%d %d\n", y, x); }

	/* arrays by name, address and element */
	buf[0] = 'o'; buf[1] = 0;
	{ char buf[2]; char *p = buf; buf[0] = 'i'; p[1] = 0; printf("%s %c\n", buf, *&buf[0]); }
	{ char garr[2]; garr[0] = 'l'; garr[1] = 0; printf("%s\n", garr); }
	printf("%s %s\n", buf, garr);

	{ enum { E = 4 }; printf("%d\n", E); }
	printf("%d\n", E);

	while (x < 3) { int i = x; x++; sum = i; }
	do { int sum = 5; x += sum; } while (x < 10);
	if (x) { int x = 0; if (!x) printf("inner %d\n", x); } else { int x = 1; printf("%d\n", x); }
	printf("%d %d %d\n", x, i, sum);

	/* statement expressions nest */
	printf("%d\n", ({ int a = 1; int b = ({ int a = 5; a + 1; }); a + b; }));

	printf("%d\n", param_shadow(3, "q"));
	printf("%d %d\n", global_shadow(), use_g());
	printf("%d %d", counter(1), counter(0));
	printf(" %d", counter(1));
	printf(" %d\n", counter(0));
	printf("%d\n", func_shadow());
	printf("%d %d %d\n", in_switch(0), in_switch(1), in_switch(2));
	printf("%d\n", later());
	return 0;
}

static int later(void) { extern int defined_below; return defined_below; }
int defined_below = 55;
