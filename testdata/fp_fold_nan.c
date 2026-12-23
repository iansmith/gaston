/* The initializer of a static object is computed by the compiler. A product or
   a quotient that is invalid gives the NaN that gcc gives it: negative if the
   signs of the operands differ, where the processor's is always positive. A NaN
   operand is the result, sign and payload, the left one if both are. */
long write(int fd, const void *buf, unsigned long n);

#define INF __builtin_inf()
#define NAN __builtin_nan("")
#define NANP __builtin_nan("0x1234")

static const double d[] = {
	0.0 * INF, 0.0 * -INF, -0.0 * INF, -0.0 * -INF, -INF * 0.0, INF * -0.0,
	0.0 / 0.0, 0.0 / -0.0, -0.0 / 0.0, -0.0 / -0.0,
	INF / INF, INF / -INF, -INF / INF, -INF / -INF,
	INF - INF, -INF + INF, INF + -INF, -INF - -INF,
	NAN * -1.0, -1.0 * NAN, -NAN * -1.0, -1.0 / -NAN, NAN / -1.0,
	1.0 - NAN, 1.0 - -NAN, NAN - 1.0, -NAN + 1.0, 1.0 + -NAN,
	NANP * NAN, NAN * NANP, -NANP + NAN, -NAN - NANP, NANP / -NAN, NAN / -NANP,
};

static const float f[] = {
	0.0f * __builtin_inff(), 0.0f * -__builtin_inff(), -0.0f / 0.0f, __builtin_inff() / -__builtin_inff(),
	__builtin_inff() - __builtin_inff(), __builtin_nanf("") * -1.0f, -1.0f - __builtin_nanf("0x1234"),
	-__builtin_nanf("0x1234") / __builtin_nanf(""),
};

static void put(unsigned long v, int digits)
{
	char buf[17];
	int i;

	for (i = digits - 1; i >= 0; i = i - 1) {
		buf[i] = "0123456789abcdef"[v & 15];
		v = v >> 4;
	}
	buf[digits] = '\n';
	write(1, buf, digits + 1);
}

int main(void)
{
	union { double d; unsigned long u; } vd;
	union { float f; unsigned u; } vf;
	unsigned i;

	for (i = 0; i < sizeof d / sizeof d[0]; i = i + 1) {
		vd.d = d[i];
		put(vd.u, 16);
	}
	for (i = 0; i < sizeof f / sizeof f[0]; i = i + 1) {
		vf.f = f[i];
		put(vf.u, 8);
	}
	return 0;
}
