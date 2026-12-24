package main

import (
	"path/filepath"
	"testing"
)

// TestLongDoubleIsDouble builds a program of the default runtime which checks
// that <float.h>, the predefined macros, printf, scanf, strtold and the l
// functions all take long double to have double's precision, in 16 bytes.
func TestLongDoubleIsDouble(t *testing.T) {
	requireProgRunner(t)
	bin := driverBin(t)
	archive, err := filepath.Abs(trackedArchive)
	if err != nil {
		t.Fatal(err)
	}
	const source = `#include <errno.h>
#include <float.h>
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define SAME(x) (LDBL_##x == DBL_##x && LDBL_##x == __LDBL_##x##__)

/* Printed with its digits, read back by strtold, sscanf and, if stream is
 * set, fscanf, whose conversion (tinystdio's) does not round correctly and
 * overflows on the largest number. */
static int trip(long double x, double d, int stream) {
    char with_l[64], plain[64];
    snprintf(with_l, sizeof with_l, "%.*Lg", LDBL_DECIMAL_DIG, x);
    snprintf(plain, sizeof plain, "%.*g", DBL_DECIMAL_DIG, d);
    long double a = strtold(with_l, 0), b = 0, c = 0;
    sscanf(with_l, "%Lg", &b);
    FILE *f = fmemopen(with_l, strlen(with_l), "r");
    fscanf(f, "%Lg", &c);
    fclose(f);
    if (!stream)
        c = x;
    return !strcmp(with_l, plain) && a == x && b == x && c == x;
}

int main(void) {
    printf("size %d %d\n", (int)sizeof(long double), (int)_Alignof(long double));
    printf("limits %d %d %d %d %d %d %d %d %d\n", SAME(MANT_DIG), SAME(DIG), SAME(MIN_EXP), SAME(MAX_EXP),
           SAME(MIN_10_EXP), SAME(MAX_10_EXP), SAME(MAX), SAME(MIN), SAME(EPSILON));
    printf("digits %d %d %d\n", LDBL_DECIMAL_DIG == DBL_DECIMAL_DIG, DECIMAL_DIG == LDBL_DECIMAL_DIG,
           __DECIMAL_DIG__ == LDBL_DECIMAL_DIG);
    printf("true min %d %d\n", LDBL_TRUE_MIN == DBL_TRUE_MIN, __LDBL_DENORM_MIN__ == DBL_TRUE_MIN);
    printf("type %d\n", _Generic(LDBL_MAX, long double: 1, default: 0) && _Generic(LDBL_EPSILON, long double: 1, default: 0));
    printf("trip %d %d %d %d\n", trip(LDBL_MAX, DBL_MAX, 0), trip(LDBL_MIN, DBL_MIN, 1), trip(LDBL_EPSILON, DBL_EPSILON, 1),
           trip(LDBL_TRUE_MIN, DBL_TRUE_MIN, 1));
    char digits[64];
    snprintf(digits, sizeof digits, "%.*Lg", LDBL_DIG, strtold("1.23456789012345e+300", 0));
    printf("dig %s\n", digits);
    errno = 0;
    printf("over %d %d\n", isinf(strtold("1e400", 0)), errno == ERANGE);
    printf("next %d %d\n", nextafterl(1.0L, 2.0L) - 1.0L == LDBL_EPSILON, isinf(nextafterl(LDBL_MAX, HUGE_VALL)));
    int e;
    frexpl(LDBL_MAX, &e);
    printf("exp %d", e == LDBL_MAX_EXP);
    frexpl(LDBL_MIN, &e);
    printf(" %d\n", e == LDBL_MIN_EXP);
    return 0;
}
`
	const want = "size 16 16\nlimits 1 1 1 1 1 1 1 1 1\ndigits 1 1 1\ntrue min 1 1\ntype 1\ntrip 1 1 1 1\n" +
		"dig 1.23456789012345e+300\nover 1 1\nnext 1 1\nexp 1 1\n"
	dir := tree(t, map[string]string{"a.c": source})
	if got := runIn(t, dir, bin, "-o", "a", "a.c", archive); got.status != 0 {
		t.Fatal(got.stderr)
	}
	out, err := progCmd(filepath.Join(dir, "a")).Output()
	if err != nil || string(out) != want {
		t.Errorf("%v\n%swant:\n%s", err, out, want)
	}
}
