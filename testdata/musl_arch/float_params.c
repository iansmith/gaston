/* The overlay's long double parameters must describe gaston's long double. */
#include "util.h"
#include "bits/float.h"

void _start_c(long *p)
{
	volatile long double one = 1.0L, x, y;
	int digits = 0;

	x = one;
	do {
		x = x / 2;
		y = one + x;
		digits++;
	} while (y != one);
	check("LDBL_MANT_DIG", digits, LDBL_MANT_DIG);

	x = LDBL_EPSILON;
	y = one + x;
	check("1+EPSILON > 1", y > one, 1);
	y = one + x / 2;
	check("1+EPSILON/2 == 1", y == one, 1);

	x = LDBL_MAX;
	y = x * 2;
	check("MAX finite", x < y, 1);
	check("MAX*2 infinite", y == y * 2, 1);
	x = one;
	for (digits = 0; x < LDBL_MAX / 2; digits++) x = x * 2;
	check("LDBL_MAX_EXP", digits + 1, LDBL_MAX_EXP);

	x = LDBL_TRUE_MIN;
	check("TRUE_MIN > 0", x > 0, 1);
	check("TRUE_MIN/2 == 0", x / 2 == 0, 1);
	x = one;
	for (digits = 1; x > LDBL_MIN; digits--) x = x / 2;
	check("LDBL_MIN_EXP", digits, LDBL_MIN_EXP);
	check("MIN power of two", x == LDBL_MIN, 1);
	finish();
}
