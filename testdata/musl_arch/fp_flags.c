/* Values and exception flags of floating-point constants, of conversions and of
 * arithmetic on them. */
#include "fp_show.h"

static double s_inf = __builtin_inf(), s_ninf = -__builtin_huge_val();
static double s_nan = __builtin_nan("0x5"), s_div = 1.0 / 0.0, s_inv = 0.0 / 0.0;
static float s_inff = __builtin_inff(), s_nanf = -__builtin_nanf("");
static double s_sum = 0.1 + 0.2;
static int s_unord = __builtin_isunordered(1.0, __builtin_nan(""));

static void run(void)
{
	volatile double nan = __builtin_nan("");
	struct { double a[3]; float f; } s = { { 1.0 / 0.0, __builtin_inf(), 2.5 }, __builtin_nanf("") };
	volatile double t;
	D(__builtin_inf());
	D(-__builtin_inf());
	D(__builtin_nan(""));
	D(-__builtin_nan(""));
	D(__builtin_nan("0x123"));
	D(__builtin_nan("12"));
	F(__builtin_inff());
	F(__builtin_nanf(""));
	F(__builtin_nanf("0x123"));
	F(-__builtin_nanf(""));
	D(__builtin_huge_val());
	F(__builtin_huge_valf());
	D(__builtin_huge_vall());
	D(__builtin_nanl(""));
	D(__builtin_infl());
	D(__builtin_nans(""));
	D((double)__builtin_nanf("0x123"));
	D(1.0/0.0);
	D(0.0/0.0);
	D(-1.0/0.0);
	F(1.0f/0.0f);
	F(0.0f/0.0f);
	D(0/0.0);
	D(__builtin_inf()-__builtin_inf());
	D(__builtin_inf()*0);
	D(__builtin_inf()+1);
	D(__builtin_nan("")+1);
	D(1.0/__builtin_inf());
	D((float)__builtin_inf());
	D(0.1+0.2);
	D(1.0/3.0);
	D(1e300*1e300);
	D(1e-300*1e-300);
	D(0.5+0.25);
	D(1.0/4);
	D(0x1p-1074/2);
	D(0x1p-1070/2);
	F(0.1);
	F(0.1f);
	F(0.5);
	F(1e300);
	F(1e-300);
	F(16777217);
	F(16777216);
	D(9007199254740993L);
	F((double)0.1f);
	F(1e39f);
	D(1e999);
	F(0.1f+0.2f);
	F(1/3.f);
	D(2.0*3.141592653589793);
	D(-0.0);
	D(0.0*-1);
	D(-(0.0));
	D(0.0-0.0);
	D(1-1.0);
	D(-0.0+0.0);
	I(1.5);
	I((int)1.5);
	I((int)1e10);
	I((int)3.0);
	I((long)1e30);
	I((unsigned)-1.0);
	I((int)__builtin_nan(""));
	I(__builtin_nan("")<1);
	I(__builtin_nan("")==1);
	I(1.0<2.0);
	I(__builtin_nan("")!=__builtin_nan(""));
	I(1.5?1:2);
	I(0.1&&1);
	D(s_inf); D(s_ninf); D(s_nan); D(s_div); D(s_inv); D(s_sum); F(s_inff); F(s_nanf);
	D(s.a[0]); D(s.a[1]); D(s.a[2]); F(s.f);
	D(-nan); D(t = __builtin_inf()); D((t = 1, t /= 0.0)); D((t = 1, t += 1));
	I(s_unord);
}

#ifdef HOSTED
int main(void) { run(); return 0; }
#else
void _start_c(long *sp) { run(); finish(); }
#endif
