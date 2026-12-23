/* isinfl.c — picolibc's libm refers to __isinfl and __isnanl and builds them
 * only for a long double wider than double's precision, which gaston's is not.
 * As glibc's, __isinfl gives the sign of the infinity. */

int __isinfl(long double x) {
    return __builtin_isinf_sign(x);
}

int __isnanl(long double x) {
    return __builtin_isnan(x);
}
