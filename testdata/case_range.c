// GNU case ranges: "case low ... high:" matches the values from low to high
// in the promoted type of the controlling expression, to which both bounds
// are converted. A range whose high is below its low matches nothing.
int printf(const char *, ...);

static int classify(int c)
{
	switch (c) {
	case '0' ... '9': return 1;
	case 'a' ... 'f':
	case 'A' ... 'F': return 2;
	case 'g' ... 'z': return 3;
	case -5 ... -1: return 4;
	case 200 ... 200: return 5; // one value
	case 1000 ... 0x7fffffff: return 6;
	case -0x7fffffff - 1 ... -1000: return 7;
	default: return 0;
	}
}

static int empty(int x)
{
	int r = 0;
	switch (x) {
	case 5 ... 1: r += 100; // matches nothing, reached by falling through only
	case 3: r += 10; break;
	case 6 ... 8: r += 1;
	case 0: r += 1000; break;
	}
	return r;
}

// The bounds in the type of the controlling expression, as tinycc/118_switch
// and gcc-torture/pr34154 have them.
static int wide(unsigned long long x)
{
	switch (x) {
	case 0 ... 9: return 1;
	case 1000000000000000000ULL ... 9999999999999999999ULL: return 19;
	case 10000000000000000000ULL ... 18446744073709551615ULL: return 20;
	default: return 0;
	}
}

static int wide_signed(long long x)
{
	switch (x) {
	case -0x7fffffffffffffffLL - 1 ... -0x100000000LL: return -2;
	case -0xffffffffLL ... -1: return -1;
	case 0: return 0;
	case 1 ... 0xffffffffLL: return 1;
	case 0x100000000LL ... 0x7fffffffffffffffLL: return 2;
	}
	return 9;
}

static int as_unsigned(unsigned x)
{
	switch (x) {
	case -3 ... -1: return 1; // 0xfffffffd to 0xffffffff
	case 0x7fffffff ... 0x80000001: return 2;
	case 5LL ... 0x100000007LL: return 3; // 5 to 7
	}
	return 0;
}

static int as_int(int x)
{
	switch (x) {
	case 0xfffffff0u ... 0xffffffffu: return 1; // -16 to -1
	case 0x100000001LL ... 0x100000003LL: return 2; // 1 to 3
	case 0x7ffffffe ... 0x80000000u: return 3; // empty
	}
	return 0;
}

static int narrow(unsigned char c, signed char s, _Bool b)
{
	int r = 0;
	switch (c) {
	case 250 ... 300: r = 1; break; // 250 to 255
	case 300 + 1 ... 400: r = 2; break; // no value
	case -3 ... 2: r = 3; break; // 0 to 2
	}
	switch (s) {
	case 100 ... 200: r += 10; break;
	case -200 ... -100: r += 20; break;
	}
	switch (b) {
	case 0 ... 5: r += 100; break;
	}
	return r;
}

enum colour { RED, GREEN, BLUE, BLACK = 10, WHITE };

static int colour(enum colour c)
{
	switch (c) {
	case RED ... BLUE: return 1;
	case BLACK ... WHITE: return 2;
	}
	return 0;
}

struct bits { unsigned u : 3; int i : 4; long long w : 40; };

static int fields(struct bits *p)
{
	int r = 0;
	switch (p->u) { case 2 ... 5: r += 1; break; case 6 ... 9: r += 2; break; }
	switch (p->i) { case -8 ... -2: r += 10; break; case -1 ... 3: r += 20; break; }
	switch (p->w) { case -(1LL << 39) ... -1: r += 100; break; case 1LL << 20 ... 1LL << 38: r += 200; break; }
	return r;
}

static int wider(__int128 x)
{
	switch (x) {
	case -3 ... 3: return 1;
	case ((__int128)1 << 70) ... ((__int128)1 << 71): return 2;
	case -((__int128)1 << 100) ... -((__int128)1 << 64): return 3;
	}
	return 0;
}

// Labels at any depth, and a range with a default between its statements.
static int nested(int x, int y)
{
	int r = 0;
	switch (x) {
	case 1 ... 3:
		switch (y) {
		case 1 ... 3: r = 11; break;
		case 4 ... 6: r = 12; break;
		default: r = 13;
		}
		break;
	default:
		r = 1;
		if (y) {
	case 10 ... 20:
			r += 20;
		}
		break;
	case 30 ... 40:
		for (r = 0; r < 3; r++) {
	case 50 ... 60:
			r += x / 10;
		}
	}
	return r;
}

int main(void)
{
	const char *s = "7cQz!";
	for (int i = 0; s[i]; i++)
		printf("%d ", classify(s[i]));
	printf("%d %d %d %d %d %d %d %d\n", classify(-5), classify(-6), classify(200), classify(201), classify(999), classify(1000),
		classify(0x7fffffff), classify(-0x7fffffff - 1));
	for (int i = 0; i <= 9; i++)
		printf("%d ", empty(i));
	printf("\n%d %d %d %d %d %d\n", wide(9), wide(10), wide(999999999999999999ULL), wide(1000000000000000000ULL),
		wide(9999999999999999999ULL), wide(18446744073709551615ULL));
	printf("%d %d %d %d %d %d\n", wide_signed(-0x7fffffffffffffffLL - 1), wide_signed(-0x100000000LL), wide_signed(-0xffffffffLL),
		wide_signed(0), wide_signed(0xffffffffLL), wide_signed(0x7fffffffffffffffLL));
	printf("%d %d %d %d %d %d %d %d\n", as_unsigned(0xfffffffc), as_unsigned(0xfffffffd), as_unsigned(0x7ffffffe), as_unsigned(0x80000001),
		as_unsigned(4), as_unsigned(5), as_unsigned(7), as_unsigned(8));
	printf("%d %d %d %d %d %d %d\n", as_int(-17), as_int(-16), as_int(-1), as_int(0), as_int(3), as_int(0x7ffffffe), as_int(-0x7fffffff - 1));
	printf("%d %d %d %d %d\n", narrow(249, 99, 0), narrow(250, 100, 1), narrow(255, 127, 1), narrow(2, -100, 0), narrow(3, -128, 1));
	printf("%d %d %d %d %d\n", colour(RED), colour(BLUE), colour(3), colour(BLACK), colour(WHITE));
	struct bits b1 = {2, -8, -(1LL << 39)}, b2 = {7, 3, 1LL << 38}, b3 = {1, -1, 5};
	printf("%d %d %d\n", fields(&b1), fields(&b2), fields(&b3));
	printf("%d %d %d %d %d %d\n", wider(-3), wider(4), wider((__int128)1 << 70), wider(((__int128)1 << 71) + 1),
		wider(-((__int128)1 << 64)), wider(-((__int128)1 << 64) + 1));
	printf("%d %d %d %d %d %d %d %d\n", nested(2, 2), nested(3, 5), nested(1, 9), nested(7, 0), nested(7, 1), nested(15, 0),
		nested(35, 0), nested(55, 0));
	return 0;
}
