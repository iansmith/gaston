/* Calls of functions that have not been declared (C90 6.3.2.2): each call
 * declares "extern int f()" for the rest of its block. No header is included:
 * the library functions are those that gcc declares itself, with their types. */

struct pair { int a, b; };

int early(void)
{
	/* defined later in this file, with and without a prototype */
	struct pair v;
	int n = twice(4) + sum3(1, 2, 3) + narrow('a', 2.5f);
	v.a = 7;
	v.b = 9;
	{
		int (*fp)() = twice; /* in scope after the call */
		n += fp(10);
	}
	return n + first(v);
}

int again(void)
{
	/* another block declares them again */
	return twice(1) + sum3(4, 5, 6);
}

main()
{
	char buf[32], *p, *q;
	double d;

	/* gcc's types: pointers and a size_t, not ints */
	p = malloc(24);
	strcpy(p, "implicit");
	q = strchr(p, 'l');
	/* 8 - 9 is a large unsigned long, not -1 */
	printf("%s %s %d %d\n", p, q, (int)sizeof(strlen(p)), strlen(p) - 9 > 0);
	memcpy(buf, p, strlen(p) + 1);
	memset(buf, 'I', 1);
	sprintf(buf + strlen(buf), "-%d", abs(-12));
	puts(buf);
	free(p);

	/* double(double) and long(long): the arguments are converted */
	d = fabs(-2) + fabs(-1.5f);
	printf("%.2f %d %ld\n", d, (int)sizeof(fabs(1)), labs(-5L) + labs(-7));

	/* plain int functions */
	printf("%d %d\n", early(), again());
	printf("%d %d %d\n", strcmp("a", "b") < 0, atoi("42"), toupper('x'));
	putchar('o');
	putchar('k');
	putchar('\n');
	if (twice(21) != 42)
		abort();
	exit(twice(3) + 1);
}

int twice(int x) { return 2 * x; }

sum3(a, b, c) { return a + b + c; }

/* the caller passed an int and a double */
narrow(c, f) char c; float f; { return c + (int)(f * 2); }

int first(struct pair v) { return v.a * 100 + v.b; }
