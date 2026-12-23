/* long double _Complex under -mlong-double-64, where long double is 8 bytes:
   two of them, so the layout and the calling convention of double _Complex,
   and a type of its own. gcc has no such mode on AArch64: ld64.want is what
   gcc prints for this file with LD defined as double. */
void putl(long v);
void putx(unsigned long v);
void putd(double d);
void puts_(const char *s);
void nl(void);

#ifndef LD
#define LD long double
#define DISTINCT _Generic((LD _Complex)0, double _Complex: 0, long double _Complex: 1) \
	+ _Generic(1.0iL, double _Complex: 0, long double _Complex: 1) \
	+ _Generic(1.0L + 1.0i, double _Complex: 0, long double _Complex: 1)
#else
#define DISTINCT 3
#endif
#define PD(z) (putd(__real__(z)), putd(__imag__(z)), nl())

typedef LD _Complex CL;

struct S { char c; CL l; float _Complex f; };

CL g1 = 1.25L + 2.5Li;
struct S g2 = {1, 3.0L - 1.0iL, 2.0f + 0.5fi};
CL g3[2] = {[1] = (CL)(0.1 + 0.2i) * (CL)(0.3 + 0.4i)};

static CL id(CL z) { return z; }
static CL sum(int n, CL a, double x, CL b, LD y, CL c, CL d, CL e) { return a + x + b + y + c + d + e + n; }
static CL vsum(int n, ...)
{
	__builtin_va_list ap;
	CL s = 0;

	__builtin_va_start(ap, n);
	while (n > 0) {
		s += __builtin_va_arg(ap, CL);
		n = n - 1;
	}
	__builtin_va_end(ap);
	return s;
}

int main(void)
{
	CL z = id(g1), w;
	struct S s = g2;
	LD x = 0.5L;

	puts_("layout "); putl(sizeof(CL) * 10000 + _Alignof(CL) * 100 + sizeof(struct S));
	puts_("distinct "); putl(DISTINCT);
	PD(z); PD(s.l); PD(g3[1]);
	w = z * s.l; PD(w);
	w = z / s.l; PD(w);
	w = z + x; PD(w);
	w = x * z; PD(w);
	w = (double _Complex)z - (float _Complex)w; PD(w);
	w = s.f; PD(w);
	z *= z; PD(z);
	z /= 3; PD(z);
	PD(sum(1, z, 2.0, w, 3.0L, g1, s.l, 1.0iL));
	PD(vsum(3, z, w, g1));
	__real__ z = __imag__ w;
	__imag__ z += x;
	PD(z);
	putl((z == z) * 10 + !z);
	return 0;
}
