// The bounds of a variable length array that a member points to are evaluated
// where the structure is defined: in the substatement, declarator or clause of
// a for statement that has the definition, not in front of the whole statement.
int printf(const char *, ...);

static int L(int v) { printf("L%d ", v); return v; }
static long buf[8];
#define SZ(n) ((int)sizeof *((struct { int (*a)[n]; } *)buf)->a)

static void end(const char *what) { printf("| %s\n", what); }

static void substatements(int yes, int no) {
	int i = 0;
	for (i = 1; i < 4; i++) printf("%d ", SZ(i));
	end("for body");
	i = 1;
	while (i < 4) printf("%d ", SZ(L(++i)));
	end("while body");
	i = 1;
	do printf("%d ", SZ(L(i))); while (++i < 3);
	end("do body");
	if (no) printf("%d ", SZ(L(1))); else printf("%d ", SZ(L(2)));
	end("else");
	if (yes) printf("%d ", SZ(L(3))); else printf("%d ", SZ(L(4)));
	end("then");
	if (no) printf("%d ", SZ(L(5)));
	end("not taken");
	if (SZ(L(yes)) == 4) if (SZ(L(2)) == 8) printf("%d ", SZ(L(3))); else printf("%d ", SZ(L(4)));
	end("nested");
	for (i = 0; i < 4; i++) switch (i) case 1: case 3: printf("%d ", SZ(L(i)));
	end("switch");
	i = 0;
	if (yes) again: i++, printf("%d ", SZ(L(i)));
	if (i < 3) goto again;
	end("label");
	i = 5;
again2: printf("%d ", SZ(L(i)));
	if (i++ < 6) goto again2;
	end("label in a block");
}

static void clauses(void) {
	int i = 7, g = 0, n = 1;
	for (i = 1; SZ(L(i)) < 99 && g++ < 2; i++) printf("b%d ", i);
	end("condition");
	g = 0;
	for (i = 3; g++ < 2; i += SZ(L(i))) printf("i%d ", i);
	end("step");
	for (int n = 3; n < 5 && SZ(n) == 12; n++) printf("%d ", n);
	end("name of the first clause");
	for (int n = 3, k = SZ(L(n)); n < 5; n++) printf("%d %d ", n, k);
	end("first clause");
	g = 0;
	for (; g++ < SZ(L(n));) printf("g%d ", g);
	end("no first clause");
	for (i = 0; i < SZ(L(1)); i += 2) for (int k = i; k < i + SZ(L(1)) / 4; k++) printf("%d,%d ", k, SZ(L(i + 1)));
	end("nested");
	i = 4;
	do g++; while (SZ(L(i)) < 16);
	end("condition of do");
}

static void declarators(void) {
	int n = 1;
	{
		int n = 3, k = SZ(n);
		printf("%d %d ", n, k);
	}
	end("name of the same declaration");
	int i = 1;
	int a = i++, b = SZ(L(i)), c = i++, d = SZ(L(i));
	printf("%d %d %d %d ", a, b, c, d);
	end("one after the other");
	int (*p)[L(2)] = SZ(L(3)) == 12 ? 0 : (void *)buf, (*q)[L(4)] = 0;
	printf("%d %d ", (int)sizeof *p, (int)sizeof *q);
	end("bound before initializer");
	struct { int (*m)[L(5)]; } s = {0}, *t = &s;
	printf("%d ", (int)sizeof *t->m);
	end("specifiers first");
}

static void labels(int k) {
	switch (k) {
	case 0: if (k == 0)
	case 1: printf("%d ", SZ(L(k + 1)));
	default: printf("d%d ", SZ(L(k + 2)));
	}
	end("case in a substatement");
}

int main(void) {
	substatements(1, 0);
	clauses();
	declarators();
	labels(0);
	labels(1);
	labels(2);
	return 0;
}
