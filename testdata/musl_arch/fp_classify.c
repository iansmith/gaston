/* The classification builtins are inline code: each gives gcc's answer and
 * raises no exception, a signalling NaN included. */
#include "fp_show.h"

#define CLASS(x) __builtin_fpclassify(1, 2, 3, 4, 5, x)

static int s_nan = __builtin_isnan(__builtin_nan(""));
static int s_inf = __builtin_isinf_sign(-__builtin_inf());
static int s_class = CLASS(0.0);
static int s_sub = __builtin_isnormal(1e-40f);
static int s_neg = !!__builtin_signbit(-0.0);

#define ALL(x) do { \
	I(__builtin_isnan(x)); I(__builtin_isinf(x)); I(__builtin_isinf_sign(x)); \
	I(__builtin_isfinite(x)); I(__builtin_isnormal(x)); I(!!__builtin_signbit(x)); \
	I(CLASS(x)); \
} while (0)

/* A signalling NaN: gcc's values, but no exception. gcc -O0 compares the value
 * with FCMP and raises invalid, which C (F.3) does not allow a classification
 * to do, so the host's flags are not the reference here. */
#ifdef HOSTED
#define QUIET_FLAGS(f) 0
#else
#define QUIET_FLAGS(f) (f)
#endif
#define Q(e) do { volatile long r; int flags; feclearexcept(31); r = (e); \
	flags = fetestexcept(31); put_long(r); line(#e, QUIET_FLAGS(flags)); } while (0)

/* The forms that name their argument's type. */
#define TYPED(d, x) do { \
	I(__builtin_isnanf(x)); I(__builtin_isnanl(d)); \
	I(__builtin_isinff(x)); I(__builtin_isinfl(d)); \
	I(__builtin_finite(d)); I(__builtin_finitef(x)); I(__builtin_finitel(d)); \
	I(!!__builtin_signbitf(x)); I(!!__builtin_signbitl(d)); \
} while (0)

static int calls;
static double once(double v) { calls++; return v; }

static void run(void)
{
	volatile double values[] = { 0.0, -0.0, 1.5, -1.5, __builtin_inf(), -__builtin_inf(),
		__builtin_nan(""), -__builtin_nan(""), 4.9e-324, 2.2250738585072009e-308,
		2.2250738585072014e-308, -1e-310, 1.7976931348623157e308, 1e-40, 1e300 };
	volatile float floats[] = { 0.0f, -0.0f, 1.5f, __builtin_inff(), -__builtin_inff(),
		__builtin_nanf(""), 1e-45f, -1e-40f, 1.17549435e-38f, 3.4028235e38f };
	volatile double snan = __builtin_nans("");
	volatile long double ld = -2.5;
	int i;

	for (i = 0; i < (int)(sizeof values / sizeof values[0]); i++) {
		volatile double v = values[i];
		ALL(v);
	}
	for (i = 0; i < (int)(sizeof floats / sizeof floats[0]); i++) {
		volatile float v = floats[i];
		ALL(v);
	}
	Q(__builtin_isnan(snan)); Q(__builtin_isinf(snan)); Q(__builtin_isinf_sign(snan));
	Q(__builtin_isfinite(snan)); Q(__builtin_isnormal(snan));
	Q(!!__builtin_signbit(snan)); Q(CLASS(snan));
	ALL(ld);
	for (i = 0; i < 3; i++) {
		volatile double d = values[2 * i + 4];
		volatile float x = floats[i + 3];
		TYPED(d, x);
	}
	/* A double outside float's range is an infinity to isinff. */
	volatile double big = 1e300;
	I(__builtin_isinff(big) != 0);

	I(CLASS(once(1.0)));
	I(__builtin_isnormal(once(2.0)));
	I(__builtin_isinf_sign(once(-__builtin_inf())));
	I(!!__builtin_signbit(once(-1.0)));
	I(calls);

	I(s_nan); I(s_inf); I(s_class); I(s_sub); I(s_neg);
}

#ifdef HOSTED
int main(void) { run(); return 0; }
#else
void _start_c(long *sp) { run(); finish(); }
#endif
