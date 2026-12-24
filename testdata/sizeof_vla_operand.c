/* sizeof evaluates an operand whose type is a variable length array type
   (C11 6.5.3.4p2), and no other operand. */
int printf(const char *, ...);

static int calls;
static int bump(void) { return ++calls; }
static int (*rows(int n, int (*p)[n]))[] {
	calls += 10;
	return (int (*)[])p;
}

int main(void) {
	int n = 5, i = 0, j = 0;
	char buf[64];
	void *v = buf;
	int a[3][n];
	int (*p)[n] = a;
	volatile int (*vp)[n] = 0;
	long s[16];

	s[0] = sizeof(*(char (*)[n + bump()])v);     /* the cast is evaluated: 6 */
	s[1] = sizeof(*(char (*)[n + bump()])v);     /* 7 */
	s[2] = sizeof(*(char (*)[n])0);              /* evaluated, nothing loaded */
	s[3] = sizeof(a[i++]);                       /* a row is a VLA: i is 1 */
	s[4] = sizeof(*p++);                         /* p moves */
	s[5] = sizeof(a[0][j++]);                    /* an int: not evaluated */
	s[6] = sizeof(*vp);
	s[7] = sizeof(a) + sizeof((a)) + sizeof(*&a);
	s[8] = sizeof(*(int (*)[n])rows(n, a));      /* the call is made */
	s[9] = sizeof(sizeof(*(char (*)[n + bump()])v)); /* a size_t: nothing evaluated */
	s[10] = sizeof(char[n + bump()]);            /* a type name with a variable size */
	s[11] = sizeof(*(char (*)[bump()][n])v);     /* the outer bound is evaluated too */
	s[12] = sizeof(**(char (*)[bump()][n])v);
	s[13] = _Alignof(*(char (*)[n + bump()])v) + __alignof__(a[i++]); /* never evaluated */
	for (int k = 0; k < 2; k++)
		s[14 + k] = sizeof(*(short (*)[n + k + bump()])v);

	for (int k = 0; k < 16; k++)
		printf("%ld ", s[k]);
	printf("| %d %d %d %d\n", i, j, (int)(p - a), calls);
	return 0;
}
