/* Calls behind a condition whose value is known although it is not a
 * constant expression need no definition, as under gcc -O0; the operands of
 * such a condition are still evaluated, once. */
int undef(int);
#define HAS_FEATURE 0
#define likely(x) __builtin_expect(!!(x), 1)

static int calls;
static int count(int v) { calls++; return v; }
static volatile int reads;

static int statements(int x)
{
	int r = 0, n = 0;
	if (x && 0) r = undef(1);
	if ((x != 0) && HAS_FEATURE) r = undef(2);
	if (x || 1) n++; else r = undef(3);
	if (!(x || 1)) r = undef(4);
	if ((x, 0)) r = undef(5);
	if (x & 0) r = undef(6);
	if (0 * x) r = undef(7);
	while (x && 0) r = undef(8);
	for (n++; x > 2 && 0; r = undef(9)) r = undef(10);
	if (!1 || (x && 0)) r = undef(11);
	if ((x && 0) || (x && 0)) r = undef(12);
	if (x) { if (0) r = undef(13); } else if (x > 3 && 0) r = undef(14);
	if (likely(x && 0)) r = undef(15);
	if ((_Bool)(x, 2) && (char)(x && 0)) r = undef(16);
	if (x ? 0 : 0) r = undef(17);
	if ((x && 0) ? 1 : (x & 0)) r = undef(18);
	if (1 ? x && 0 : x) r = undef(19);
	/* The constant operand is any constant expression. */
	if ((x != 0) && (sizeof("") == 2u)) r = undef(25);
	if (x && -0) r = undef(26);
	if (x && (long)(sizeof x == 8)) r = undef(27);
	if (x && __builtin_constant_p(x + 1)) r = undef(28);
	if (x || !(sizeof x == 8)) n += 0; else r = undef(29);
	return r == 0 && n == 2 ? 0 : 1;
}

static int expressions(int x)
{
	int r = (x && 0) ? undef(20) : 2;
	r += x && 0 && undef(21);
	r += (x || 1) ? 3 : undef(22);
	r += (x || 1) || undef(23);
	r += (x || 1) ?: undef(24);
	return r == 7 ? 0 : 2;
}

/* What is evaluated: every operand that gcc evaluates, once. */
static int effects(int x)
{
	int n = 0;
	if (count(1) && 0) n += undef(30);
	if (calls != 1) return 3;
	if (count(0) || 1) n++; else n += undef(31);
	if (calls != 2 || n != 1) return 4;
	while (count(1) && 0) n += undef(32);
	for (n++; (count(1), 0); n += undef(33)) n += undef(34);
	if (calls != 4 || n != 2) return 5;
	n += (count(5) * 0) ? undef(35) : 10;
	n += count(1) && 0 && undef(36);
	n += (count(0) || 1) ?: undef(37);
	if (calls != 7 || n != 13) return 6;
	if (reads && 0) n += undef(38);
	if (x++ && 0) n += undef(39);
	if ((x++, 0) || (x++ & 0)) n += undef(40);
	if (x != 10) return 7;
	/* Not known: a value that a narrower type may change, a product of
	 * doubles, and a condition that a label leads into. */
	if ((char)(x, 256)) return 8;
	if (x * 0.0) return 9;
	goto in;
	if (x && 0) {
in:
		n = count(100);
	}
	return n == 100 && calls == 8 ? 0 : 10;
}

int main(void)
{
	int r = statements(3);
	if (!r) r = expressions(3);
	if (!r) r = effects(7);
	return r;
}
