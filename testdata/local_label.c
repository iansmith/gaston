// "__label__ a;" at the start of a block declares a label of that block: a
// goto or &&a inside the block means it, and the same name outside the block
// is another label.
int printf(const char *, ...);

// A macro with a label in it, used twice in one function and nested in itself.
#define FIND(arr, n, v) ({ \
	__label__ found, done; \
	int at = -1; \
	for (int i = 0; i < (n); i++) \
		if ((arr)[i] == (v)) { at = i; goto found; } \
	goto done; \
found: \
	at += 100; \
done: \
	at; })

static int find2(const int *a, const int *b, int n, int v)
{
	return FIND(a, n, v) * 1000 + FIND(b, n, FIND(a, n, v) - 100);
}

// The labels of two blocks, of a block inside a block, and of the function.
static int scopes(int x)
{
	int r = 0;
again:
	{
		__label__ again;
		int n = 0;
	again:
		if (n++ < x)
			goto again;
		r += n;
		{
			__label__ again, out;
			if (n > 3)
				goto out;
			n = 10;
		again:
			if (n++ < 12)
				goto again;
			r += n * 10;
		out:
			r += 1000;
		}
		if (n == 13) { // back to the label of this block, declared above
			n = 100;
			goto again;
		}
	}
	{
		__label__ again;
		goto again;
		r += 7;
	again:
		r += 10000;
	}
	if (r < 30000)
		goto again; // the label of the function
	return r;
}

// Declared in a block and defined in a block inside it; used before it.
static int inner(int x)
{
	__label__ top, bottom;
	int r = 0;
	goto bottom;
	{
	top:
		r += 5;
		if (r > 12)
			return r;
	}
	{
		{
	bottom:
			r += x;
		}
	}
	goto top;
}

// The address of a local label, as gcc.c-torture/execute/980526-1.c takes it.
static int doit(int x)
{
	__label__ lbl1;
	__label__ lbl2;
	static int init;
	static void *jtab[2];

	if (!init) {
		jtab[0] = &&lbl1;
		jtab[1] = &&lbl2;
		init = 1;
	}
	goto *jtab[x];
lbl1:
	return 1;
lbl2:
	return 2;
}

static int addresses(int x)
{
	int r = 0;
	void *outer = &&l;
	{
		__label__ l;
		static const void *const tab[] = { &&l, &&m };
		void *p = &&l;
		if (x == 0)
			goto *p;
		if (x < 3)
			goto *tab[x - 1];
		goto *outer;
	l:
		r += 1;
	}
	return r;
m:
	return r + 20;
l:
	return r + 300;
}

// In a loop, a switch and both branches of an if; a name that is a variable too.
static int forms(int x)
{
	int out = 0;
	for (int i = 0; i < 4; i++) {
		__label__ out, next;
		if (i == x)
			goto out;
		goto next;
	out:
		out += 100;
	next:
		out += 1;
	}
	switch (x) {
		__label__ here;
	case 1:
		goto here;
	case 2:
		out += 5000;
	here:
		out += 10000;
	}
	if (x) {
		__label__ a;
		goto a;
		out = -1;
	a:;
	} else {
		__label__ a;
		goto a;
		out = -2;
	a:;
	}
	return out;
}

// gcc.c-torture/execute/930406-1.c
static int stmt_expr(void)
{
	int x = 1;
	({
		__label__ mylabel;
	mylabel:
		x++;
		if (x != 3)
			goto mylabel;
	});
	return x;
}

int main(void)
{
	static const int a[] = {4, 8, 15, 16, 23, 42}, b[] = {5, 3, 1, 0, 2, 4};
	printf("%d %d %d\n", find2(a, b, 6, 15), find2(a, b, 6, 4), find2(a, b, 6, 7));
	printf("%d %d %d\n", scopes(0), scopes(2), scopes(5));
	printf("%d %d\n", inner(3), inner(20));
	printf("%d %d\n", doit(0), doit(1));
	printf("%d %d %d %d\n", addresses(0), addresses(1), addresses(2), addresses(3));
	printf("%d %d %d %d\n", forms(0), forms(1), forms(2), forms(9));
	printf("%d\n", stmt_expr());
	return 0;
}
