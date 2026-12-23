/* Complex objects with static storage duration: their initializers are constant
   expressions that the compiler folds. fold.c, which the test generates, has
   the table of products and quotients. */
void putl(long v);
void putx(unsigned long v);
void putd(double d);
void putf(float f);
void puts_(const char *s);
void nl(void);

#define PD(z) (putd(__real__(z)), putd(__imag__(z)), nl())
#define PF(z) (putf(__real__(z)), putf(__imag__(z)), nl())
#define I 1.0fi
#define INF __builtin_inf()
#define NAN __builtin_nan("")

double _Complex g1 = 1.5 + 2.5i;
static float _Complex g2 = 3.0f - 4.0fi;
long double _Complex g3 = 1.25L + 2.5Li;
double _Complex g4;
double _Complex g5 = 7;
float _Complex g6 = 0.5;
double _Complex g7 = 0.1f;
double _Complex g8 = 1.0 + 2.0 * I;
double _Complex g9 = (1.0 + 2.0 * I) * (3.0 - 1.0 * I) / (0.5 + 0.25i) - 2.0;
double _Complex g10 = __builtin_complex(-0.0, -0.0);
double _Complex g11 = -(0.0 + 0.0i);
double _Complex g12 = ~(1.0 + 2.0i);
double _Complex g13 = -0.0 + 0.0i;          /* the imaginary part is +0 */
double _Complex g14 = INF * I;              /* NaN + inf i: the real 0 * inf */
double _Complex g15 = -INF * I;
double _Complex g16 = __builtin_complex(0.0, INF) * I;
double _Complex g17 = 1.0 / __builtin_complex(0.0, 0.0);
double _Complex g18 = __builtin_complex(INF, NAN) * __builtin_complex(NAN, -1.0);
double _Complex g19 = (0.1 + 0.2i) * (0.3 + 0.4i);
float _Complex g20 = (0.1f + 0.2fi) / (0.3f + 0.4fi);
double _Complex g21 = (float _Complex)(0.1 + 0.2i);
double _Complex g22 = (double)(1.5 + 9.0i) + (int)(2.75 - 1.0i);
double g23 = __real__(1.0 + 2.0i) + __imag__(3.0 + 4.0i);
int g24 = __real__ 5 + __imag__ 5;
int g25 = (int)(3.5 + 2.0i);
float g26 = 1.0fi == 1.0i;
int g27 = (1.0 + 2.0i != 1.0) + 2 * !(0.0 + 0.0i) + 4 * ((0.0 + 1.0i) ? 1 : 0);
double _Complex a1[] = {1, 2.0i, 3 + 4.0i * 1.0, [5] = -1.0i};
struct S { char c; long double _Complex l; float _Complex f; double _Complex d[2]; };
struct S s1 = {1, 3.0L - 1.0iL, 2.0f + 0.5fi, {1.0, I}};
union U { float _Complex f; double d; } u1 = {1.0 - 2.0i};
const double _Complex *const gp = &a1[2];
enum { E = (int)(42.5 + 1.0i) };
int a2[(int)sizeof(double _Complex[2]) == 32 ? 1 : -1];

int main(void)
{
	static float _Complex l1 = 0.25 * I;
	static double _Complex l2[2] = {[1] = 2.0 - 2.0i};
	int i;

	PD(g1); PF(g2); PD(g3); PD(g4); PD(g5); PF(g6); PD(g7); PD(g8); PD(g9); PD(g10);
	PD(g11); PD(g12); PD(g13); PD(g14); PD(g15); PD(g16); PD(g17); PD(g18); PD(g19); PF(g20);
	PD(g21); PD(g22);
	putd(g23); putl(g24); putl(g25); putf(g26); putl(g27);
	putl(sizeof a1 / sizeof a1[0]);
	for (i = 0; i < 6; i = i + 1)
		PD(a1[i]);
	putl(s1.c); PD(s1.l); PF(s1.f); PD(s1.d[0]); PD(s1.d[1]);
	PF(u1.f); PD(*gp);
	PF(l1); PD(l2[0]); PD(l2[1]);
	putl(E);
	return 0;
}
