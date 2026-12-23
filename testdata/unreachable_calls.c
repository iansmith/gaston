/* Calls that a constant condition excludes need no definition; code that a
 * label leads into, or whose condition is not constant, stays. */
#define SHIFT(x, s) (sizeof(x) == sizeof(int) ? (x) << (s) \
	: sizeof(x) == sizeof(long) ? (x) << (s) : undef_size(x, s))
long undef_size(long, int);
int undef(int);

__attribute__((weak)) extern int absent;
int present;
int defined(void) { return 1; }

static int expressions(int x, long l, double d)
{
	if (SHIFT(x, 2) != x * 4 || SHIFT(l, 40) != l * 0x10000000000) return 1;
	if ((sizeof x == 8 && undef(1)) || !(sizeof x == 4 || undef(2))) return 2;
	if ((0.5 ? 3 : undef(3)) != 3 || (0.0 ? undef(4) : d) != d) return 3;
	if ((1 ? x : undef(5) + 0.5) / 2 != 3.5) return 4; /* still a double */
	0 ? (void)undef(6) : (void)0;
	/* Side effects of the operands that are evaluated. */
	if (!(x++ || 1) || !(1 && x++)) return 5;
	return x == 9 ? 0 : 6;
}

static int statements(int x)
{
	int n = 0;
	if (sizeof x == 8) undef(1);
	if (sizeof x == 4) n++; else undef(2);
	while (0) undef(3);
	for (n++; 0; undef(4)) undef(5);
	do { if (x) continue; n += 100; } while (0);
	if (0) {
		switch (x) { case 1: undef(6); break; default: undef(7); }
	}
	return n;
}

static int labels(int x)
{
	int n = 0;
	switch (x) {
	case 0:
		if (0) {
			n += 100;
	case 1:
			n += 1;
		}
		while (0) {
	case 2:
			n += 2;
		}
	}
	if (x == 3) goto in_dead;
	if (0) {
		n += 100;
in_dead:
		n += 4;
	}
	if (1) n += 8;
	else {
in_else:
		n += 16;
	}
	if (x == 4 && n == 8) goto in_else;
	return n;
}

int main(void)
{
	int e;
	if ((e = expressions(7, 5, 1.5))) return e;
	if (statements(1) != 2) return 10;
	if (labels(0) != 8 || labels(1) != 9 || labels(2) != 10) return 11;
	if (labels(3) != 12 || labels(4) != 24) return 12;
	/* An address is not a constant condition: a weak symbol may be null. */
	if (&absent) return 13;
	if (&absent ? 1 : 0) return 14;
	if (!&absent && &present && defined) return 0;
	return 15;
}
