/* Comparisons with a NaN: the operators < <= > >= raise the invalid exception,
 * == and != and the isless family do not. */
#include "fp_show.h"

static int s_less = __builtin_isless(1.0, 2.0), s_greater = __builtin_isgreater(1.0f, 2);

static int finite(double x) { return __builtin_isfinite(x); }
static int normal(double x) { return __builtin_isnormal(x); }
static int classify(double x) { return __builtin_fpclassify(0, 1, 2, 3, 4, x); }
static int negative(double x) { return __builtin_signbit(x) != 0; }

static int calls;
static double next(double d) { calls++; return d; }

static void run(void)
{
	volatile double nan = __builtin_nan(""), one = 1;
	volatile float nanf = __builtin_nanf(""), onef = 1;
	I(nan<one);
	I(nan<=one);
	I(nan>one);
	I(nan>=one);
	I(nan==one);
	I(nan!=one);
	I(!(nan<one));
	I(!nan);
	I(nan&&1);
	I(nan?1:2);
	I(nan<one||nan>one);
	I(__builtin_isless(nan,one));
	I(__builtin_isgreater(nan,one));
	I(__builtin_islessequal(nan,one));
	I(__builtin_isgreaterequal(nan,one));
	I(__builtin_islessgreater(nan,one));
	I(__builtin_isunordered(nan,one));
	I(__builtin_isnan(nan));
	I(__builtin_isinf(nan));
	I(finite(nan));
	I(normal(nan));
	I(classify(nan));
	I(negative(nan));
	I(nanf < onef);
	I(nanf <= onef);
	I(nanf > onef);
	I(nanf >= onef);
	I(nanf == onef);
	I(nanf != onef);
	I(__builtin_isless(nanf, onef));
	I(__builtin_isless(one, 2));
	I(__builtin_isgreaterequal(one, 1));
	I(__builtin_islessgreater(one, 1));
	I(__builtin_isunordered(one, 1));
	I(__builtin_isless(next(1), next(2)));
	I(calls);
	I(nan < one ? 1 : 2);
	I(one < 1e999);
	I(s_less); I(s_greater);
}

#ifdef HOSTED
int main(void) { run(); return 0; }
#else
void _start_c(long *sp) { run(); finish(); }
#endif
