/* fabs and fmax as builtins are inline code, with gcc's values: fmax takes a
 * number over a quiet NaN. */
#include "fp_show.h"

static void run(void)
{
	volatile double nan = __builtin_nan(""), one = 1, two = -2, zero = 0.0, neg = -0.0;
	volatile float nanf = __builtin_nanf(""), onef = 1.5f, twof = -2.5f;
	D(__builtin_fabs(two));
	D(__builtin_fabs(neg));
	D(__builtin_fabs(-nan));
	F(__builtin_fabsf(twof));
	D(__builtin_fabsl(two));
	D(__builtin_fabs(-3));
	D(__builtin_fmax(one, two));
	D(__builtin_fmax(two, one));
	D(__builtin_fmax(nan, two));
	D(__builtin_fmax(two, nan));
	D(__builtin_fmax(nan, nan));
	D(__builtin_fmax(neg, zero));
	D(__builtin_fmax(zero, neg));
	F(__builtin_fmaxf(onef, twof));
	F(__builtin_fmaxf(nanf, twof));
	D(__builtin_fmaxl(one, two));
}

#ifdef HOSTED
int main(void) { run(); return 0; }
#else
void _start_c(long *sp) { run(); finish(); }
#endif
