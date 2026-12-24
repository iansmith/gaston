/* The distance between two labels of a function is a constant: a static
   table of them is the position-independent form of a table of label
   addresses (gcc's manual, "Labels as Values"). The distances themselves
   depend on the code generated, so the program prints what they are used
   for and how they compare with the same expressions evaluated at run time. */
int printf(const char *, ...);

static int run(int i) {
	static const int d[] = { &&a - &&a, &&b - &&a, &&c - &&a };
	static const long e = &&c - &&b;
	int r = 0;
	goto *(&&a + d[i]);
a:	r += 1;
b:	r += 10;
c:	r += 100;
	return r + (e > 0) * 1000 + (e == &&c - &&b) * 10000;
}

/* The same label names in another function, and other sizes. */
static int sizes(void) {
	static signed char c1 = &&b - &&a;
	static short s1 = &&a - &&b;
	static unsigned u1 = &&a - &&b;
	static long l1 = &&b - &&a, l2 = -(&&b - &&a), l3 = (&&b - &&a) + 5, l4 = 3 + (&&a - &&b) - 1;
	static long l5 = (&&a - &&b) + (&&c - &&a), l6 = (&&a - &&b) + (&&b - &&a), l7 = (&&a + 4) - (&&b + 8), l8 = (long)&&c - (long)&&a;
	static long l9 = (char *)&&c - (char *)&&b, l10 = +(&&c - &&a), l11 = (&&b - &&a) - (&&b - &&a);
	static int i1 = (int)(&&b - &&a) + 1, i2 = &&a - &&c;
	static void *p1 = &&a + (&&b - &&a), *p2 = &&c - 0;
	static long r1[4] = { [1 ... 2] = &&c - &&a, &&b - &&a };
	static struct { char tag; short off; long big; } st[2] = { { 1, &&b - &&a, &&c - &&a }, { 2, &&c - &&b } };
	int ok = 0;
	long ba = &&b - &&a, cb = &&c - &&b, ca = &&c - &&a;
a:	ok += c1 == (signed char)ba && s1 == (short)-ba && u1 == (unsigned)-ba;
b:	ok += l1 == ba && l2 == -ba && l3 == ba + 5 && l4 == 2 - ba;
c:	ok += l5 == cb && l6 == 0 && l7 == -ba - 4 && l8 == ca && l9 == cb && l10 == ca && l11 == 0;
	ok += i1 == ba + 1 && i2 == -ca && p1 == &&b && p2 == &&c;
	ok += r1[0] == 0 && r1[1] == ca && r1[2] == ca && r1[3] == ba;
	ok += st[0].tag == 1 && st[0].off == (short)ba && st[0].big == ca && st[1].tag == 2 && st[1].off == (short)cb && st[1].big == 0;
	return ok * 10 + (ba > 0 && cb > 0 && ca == ba + cb);
}

/* What the constant folding takes for known, as gcc does. */
static int truths(void) {
	static int t1 = &&a - &&b ? 1 : 2, t2 = !(&&a - &&b), t3 = (&&a - &&b) && 1, t4 = &&a == &&b, t5 = &&a != &&b, t6 = &&a - &&b == 0, t7 = &&a == &&a;
	int n = 0;
a:	n++;
	n++;
b:	return t1 * 1000000 + t2 * 100000 + t3 * 10000 + t4 * 1000 + t5 * 100 + t6 * 10 + t7;
}

/* Tables of other widths, and a function in a section of its own. */
static int placed(int i) {
	static const short d[] = { &&x - &&x, &&y - &&x, &&z - &&x };
	goto *(&&x + d[i]);
x:	return 7;
y:	return 8;
z:	return 9;
}
__attribute__((section(".text.side"), noinline)) static int side(int i) {
	static const int d[] = { &&x - &&z, &&y - &&z, &&z - &&z };
	static const char near[] = { 1, &&z - &&z, 2 };
	goto *(&&z + d[i]);
x:	return 70 + near[0];
y:	return 80 + near[1];
z:	return 90 + near[2];
}

/* An automatic table with constant elements. */
static int automatic(int i) {
	int d[] = { &&a - &&a, &&b - &&a, [3] = &&c - &&a };
	long e[2] = { &&c - &&b, i };
	goto *(&&a + d[i]);
a:	return 1 + (e[0] == &&c - &&b);
b:	return 3 + (int)e[1];
c:	return 5 + (d[2] == 0);
}

int main(void) {
	printf("%d %d %d\n", run(0), run(1), run(2));
	printf("%d %d\n", sizes(), truths());
	printf("%d %d %d %d %d %d\n", placed(0), placed(1), placed(2), side(0), side(1), side(2));
	printf("%d %d %d\n", automatic(0), automatic(1), automatic(3));
	return 0;
}
