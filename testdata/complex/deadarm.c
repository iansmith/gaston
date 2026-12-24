/* A conditional expression of complex type whose condition is constant: the
   arm that is not taken is not compiled, as with gcc, so a function called
   only there need not exist. This is how musl's <tgmath.h> selects: each
   macro is a chain of them over every function of a family. */
void putl(long v);
void putd(double d);
void putf(float f);
void puts_(const char *s);
void nl(void);

float _Complex nowhere_f(float _Complex z);
double _Complex nowhere_d(double _Complex z);
long double _Complex nowhere_l(long double _Complex z);
_Complex int nowhere_i(int x);
int nowhere(void);

static double _Complex twice(double _Complex z) { return z + z; }
static float _Complex twicef(float _Complex z) { return z + z; }
static double half(double x) { return x / 2; }

#define PD(z) (putd(__real__(z)), putd(__imag__(z)), nl())
#define PF(z) (putf(__real__(z)), putf(__imag__(z)), nl())
#define PI(z) (putl(__real__(z)), putl(__imag__(z)), nl())

/* As the header's: by the size of the argument. */
#define SEL(x) ( \
	sizeof(x) == sizeof(float _Complex) && sizeof(x) != sizeof(double) ? nowhere_f(x) : \
	sizeof(x) == sizeof(long double _Complex) ? nowhere_l(x) : \
	sizeof(x) == sizeof(double _Complex) ? twice(x) : \
	half(x))

int main(void)
{
	double _Complex z = 1.5 + 2.5i;
	double d = 9.0;
	float _Complex f = 2.0f - 1.0fi;
	_Complex int ci = 3 + 4i;
	int n = 5;

	PD(SEL(z));
	PD(SEL(d));
	PD(1 ? z : nowhere_d(z));
	PD(0 ? nowhere_d(z) : z);
	PD(sizeof(int) == 4 ? twice(z) : nowhere_f(f));
	PF(0 ? nowhere_f(f) : twicef(f));
	PD(0 ? nowhere_f(f) : d);
	PD(1 ? d : nowhere_d(z));
	PD(0 ? nowhere() : z);
	PD(1 ? z : nowhere());
	PI(0 ? nowhere_i(n) : ci);
	PI(1 ? ci : nowhere_i(n));
	PI(0 ? nowhere_i(n) : n);
	PD(0 ? nowhere_i(n) : d);
	PD(1 ? 0 ? nowhere_d(z) : z : nowhere_l(z));
	PD((0 ? nowhere_d(z) : z) + (1 ? d : nowhere_f(f)));
	/* The size of a conditional expression needs neither arm. */
	putl(sizeof(n ? nowhere_d(z) : nowhere_f(f))); putl(sizeof(0 ? nowhere_l(z) : d)); nl();
	return 0;
}
