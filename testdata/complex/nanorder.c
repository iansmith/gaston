/* Which NaN an operation of a real and a complex operand returns when both are
   NaNs: the first operand of the instruction, so this shows the order gaston
   gives the operands. It is gcc's for these forms. */
void putl(long v);
void puts_(const char *s);
void nl(void);

double g;
float gf;
double h(void) { return g; }
#define D double _Complex
#define F float _Complex
D f1(D z, double x) { return z * x; }
D f2(D z, double x) { return x * z; }
D f3(D z, double x) { return z + x; }
D f4(D z, double x) { return x + z; }
D f5(D z, double x) { return g + z; }
D f6(D z, double x) { return z + g; }
D f7(D z, double x) { return h() + z; }
D f8(D z, double x) { return z + h(); }
D f9(D z, double *x) { return *x + z; }
D f10(D z, double *x) { return z + *x; }
D f11(D *z, double x) { return *z + x; }
D f12(D *z, double x) { return x + *z; }
D f13(D z, double x) { z += x; return z; }
D f14(D z, double x) { z *= x; return z; }
D f15(D z, double x) { return g * z; }
D f16(D z, double x) { return z * g; }
D f17(D z, double x) { return h() * z; }
D f18(D z, double x) { return z * h(); }
F f19(F z, float x) { return z * x; }
F f20(F z, float x) { return x * z; }
F f21(F z, float x) { return z + x; }
F f22(F z, float x) { return x + z; }
F f23(F z, float x) { z += x; return z; }
F f24(F z, float x) { z *= x; return z; }

static double mk(unsigned long p)
{
	union { unsigned long u; double d; } v;
	v.u = 0x7ff8000000000000 | p;
	return v.d;
}

static float mkf(unsigned p)
{
	union { unsigned u; float f; } v;
	v.u = 0x7fc00000 | p;
	return v.f;
}

static void show(const char *what, D r)
{
	union { double d; unsigned long u; } re, im;
	re.d = __real__ r;
	im.d = __imag__ r;
	puts_(what);
	putl((re.u & 15) * 10 + (im.u & 15));
}

static void showf(const char *what, F r)
{
	union { float f; unsigned u; } re, im;
	re.f = __real__ r;
	im.f = __imag__ r;
	puts_(what);
	putl((re.u & 15) * 10 + (im.u & 15));
}

int main(void)
{
	D z = __builtin_complex(mk(1), mk(2));
	F zf = __builtin_complex(mkf(1), mkf(2));
	double x = mk(3);
	float xf = mkf(3);

	g = x;
	show("z*x ", f1(z, x));
	show("x*z ", f2(z, x));
	show("z+x ", f3(z, x));
	show("x+z ", f4(z, x));
	show("g+z ", f5(z, x));
	show("z+g ", f6(z, x));
	show("h()+z ", f7(z, x));
	show("z+h() ", f8(z, x));
	show("*x+z ", f9(z, &x));
	show("z+*x ", f10(z, &x));
	show("*z+x ", f11(&z, x));
	show("x+*z ", f12(&z, x));
	show("z+=x ", f13(z, x));
	show("z*=x ", f14(z, x));
	show("g*z ", f15(z, x));
	show("z*g ", f16(z, x));
	show("h()*z ", f17(z, x));
	show("z*h() ", f18(z, x));
	showf("zf*xf ", f19(zf, xf));
	showf("xf*zf ", f20(zf, xf));
	showf("zf+xf ", f21(zf, xf));
	showf("xf+zf ", f22(zf, xf));
	showf("zf+=xf ", f23(zf, xf));
	showf("zf*=xf ", f24(zf, xf));
	return 0;
}
