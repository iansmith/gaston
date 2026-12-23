/* Complex arithmetic over a table of values with zeros, infinities and NaNs in
   each part: every result must have the bits gcc's has, whose products and
   quotients come from libgcc's __muldc3, __mulsc3, __divdc3 and __divsc3.
   A line is a sum over 22 * 22 * 22 second operands; with -DDETAIL every result is
   printed as well. */
void putl(long v);
void putx(unsigned long v);
void putd(double d);
void putf(float f);
void puts_(const char *s);
void nl(void);

#define N 22
static volatile double dv[N];
static volatile float fv[N];

static void values(void)
{
	double inf = __builtin_inf(), nan = __builtin_nan("");
	union { unsigned long u; double d; } tiny, payload;
	int i;

	tiny.u = 1;
	payload.u = 0xfff8000000001234;
	dv[0] = 0.0;     dv[1] = -0.0;    dv[2] = 1.0;     dv[3] = -1.0;
	dv[4] = 1.5;     dv[5] = -2.25;   dv[6] = inf;     dv[7] = -inf;
	dv[8] = nan;     dv[9] = payload.d; dv[10] = 0x1.fffffffffffffp+1023; dv[11] = -0x1.fffffffffffffp+1023;
	dv[12] = 0x1p-1022; dv[13] = tiny.d; dv[14] = 1e308; dv[15] = -1e-308;
	dv[16] = 0.1;    dv[17] = 3.0;    dv[18] = 1e200;  dv[19] = 1e-200;
	dv[20] = 0x1.fffffffffffffp+1022; dv[21] = 0x1.0000000000001p-52;
	for (i = 0; i < N; i = i + 1)
		fv[i] = dv[i];
	fv[10] = 0x1.fffffep+127f; fv[11] = -0x1.fffffep+127f; fv[12] = 0x1p-126f; fv[13] = 0x1p-149f;
	fv[14] = 1e38f;  fv[15] = -1e-38f; fv[18] = 1e20f; fv[19] = 1e-20f;
	fv[20] = 0x1.fffffep+126f; fv[21] = 0x1.000002p-23f;
}

static unsigned long sum;

static void add(unsigned long bits)
{
	sum = (sum ^ bits) * 0x100000001b3 + (sum >> 47);
}

static void outd(double _Complex z)
{
	union { double d; unsigned long u; } re, im;
	re.d = __real__ z;
	im.d = __imag__ z;
	add(re.u);
	add(im.u);
#ifdef DETAIL
	putx(re.u); putx(im.u);
#endif
}

static void outf(float _Complex z)
{
	union { float f; unsigned u; } re, im;
	re.f = __real__ z;
	im.f = __imag__ z;
	add(re.u);
	add(im.u);
#ifdef DETAIL
	putx(re.u); putx(im.u);
#endif
}

/* One line for all the results with the first operand's real part dv[a]. */
static unsigned long sums[8];

static void line(int kind, const char *what, int a, int b)
{
	sums[kind] = sums[kind] * 31 + sum;
	sum = 0;
#ifdef DETAIL
	nl();
	puts_(what);
	putl(a * 100 + b);
#endif
	if (b != N - 1)
		return;
	puts_(what);
	putl(a);
	putx(sums[kind]);
	nl();
	sums[kind] = 0;
}

int main(void)
{
	int a, b, c, d;

	values();
	/* Both operands complex. */
	for (a = 0; a < N; a = a + 1)
		for (b = 0; b < N; b = b + 1) {
			double _Complex z = __builtin_complex(dv[a], dv[b]);
			float _Complex zf = __builtin_complex(fv[a], fv[b]);
			for (c = 0; c < N; c = c + 1)
				for (d = 0; d < N; d = d + 1) {
					double _Complex w = __builtin_complex(dv[c], dv[d]);
					outd(z * w);
				}
			line(0, "d* ", a, b);
			for (c = 0; c < N; c = c + 1)
				for (d = 0; d < N; d = d + 1) {
					double _Complex w = __builtin_complex(dv[c], dv[d]);
					outd(z / w);
				}
			line(1, "d/ ", a, b);
			for (c = 0; c < N; c = c + 1)
				for (d = 0; d < N; d = d + 1) {
					float _Complex wf = __builtin_complex(fv[c], fv[d]);
					outf(zf * wf);
				}
			line(2, "f* ", a, b);
			for (c = 0; c < N; c = c + 1)
				for (d = 0; d < N; d = d + 1) {
					float _Complex wf = __builtin_complex(fv[c], fv[d]);
					outf(zf / wf);
				}
			line(3, "f/ ", a, b);
			for (c = 0; c < N; c = c + 1)
				for (d = 0; d < N; d = d + 1) {
					double _Complex w = __builtin_complex(dv[c], dv[d]);
					float _Complex wf = __builtin_complex(fv[c], fv[d]);
					outd(z + w); outd(z - w); outf(zf + wf); outf(zf - wf);
					outd(z * wf); outd(wf / z); outd(zf + w);
					add(z == w); add(z != w); add(zf == wf); add(zf != w);
				}
			line(4, "+- ", a, b);
		}
	/* One operand real: it is not converted to complex. */
	for (a = 0; a < N; a = a + 1)
		for (b = 0; b < N; b = b + 1) {
			double _Complex z = __builtin_complex(dv[a], dv[b]);
			float _Complex zf = __builtin_complex(fv[a], fv[b]);
			for (c = 0; c < N; c = c + 1) {
				double x = dv[c];
				float xf = fv[c];
				outd(z + x); outd(x + z); outd(z - x); outd(x - z);
				outd(z * x); outd(x * z); outd(z / x); outd(x / z);
				outf(zf + xf); outf(xf + zf); outf(zf - xf); outf(xf - zf);
				outf(zf * xf); outf(xf * zf); outf(zf / xf); outf(xf / zf);
				outd(zf * x); outd(xf / z); outd(z - xf); outd(x + zf);
				add(z == x); add(x != z); add(zf == xf); add(xf != z);
				outd(-z); outd(~z); outd(+z); outf(-zf); outf(~zf);
			}
			line(5, "re ", a, b);
		}
	return 0;
}
