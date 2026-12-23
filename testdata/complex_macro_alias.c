/* "complex" is a macro for _Complex (C99 7.3.1p1), also in gaston's built-in
 * <complex.h>. gaston must reject it: see complex_test.go. */

#include <complex.h>

complex double identity_d(complex double z) {
    return z;
}

void main(void) {
    complex double a = 2;
    output((int)identity_d(a));
}
