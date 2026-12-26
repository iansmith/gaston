/* float.h — gaston floating-point limit constants */
#ifndef GASTON_FLOAT_H
#define GASTON_FLOAT_H

/* double */
#define DBL_MANT_DIG    53
#define DBL_DIG         15
#define DBL_MIN_EXP     (-1021)
#define DBL_MAX_EXP     1024
#define DBL_MIN_10_EXP  (-307)
#define DBL_MAX_10_EXP  308
#define DBL_MAX         1.7976931348623157e+308
#define DBL_MIN         2.2250738585072014e-308
#define DBL_EPSILON     2.2204460492503131e-16
#define DBL_DECIMAL_DIG 17

/* float */
#define FLT_MANT_DIG    24
#define FLT_DIG         6
#define FLT_MIN_EXP     (-125)
#define FLT_MAX_EXP     128
#define FLT_MIN_10_EXP  (-37)
#define FLT_MAX_10_EXP  38
#define FLT_MAX         3.4028235e+38F
#define FLT_MIN         1.1754944e-38F
#define FLT_EPSILON     1.1920929e-07F
#define FLT_DECIMAL_DIG 9

/* long double has double's precision, except with -musl.
   LDBL_MANT_DIG == 53 is the signal picolibc/fdlibm use to detect this. */
#if __LDBL_MANT_DIG__ == 113 /* with -musl */
#define LDBL_MANT_DIG    __LDBL_MANT_DIG__
#define LDBL_DIG         __LDBL_DIG__
#define LDBL_MIN_EXP     __LDBL_MIN_EXP__
#define LDBL_MAX_EXP     __LDBL_MAX_EXP__
#define LDBL_MIN_10_EXP  __LDBL_MIN_10_EXP__
#define LDBL_MAX_10_EXP  __LDBL_MAX_10_EXP__
#define LDBL_MAX         __LDBL_MAX__
#define LDBL_MIN         __LDBL_MIN__
#define LDBL_EPSILON     __LDBL_EPSILON__
#define LDBL_DECIMAL_DIG __LDBL_DECIMAL_DIG__
#define LDBL_TRUE_MIN    __LDBL_DENORM_MIN__
#define DECIMAL_DIG      __DECIMAL_DIG__
#else
#define LDBL_MANT_DIG    53
#define LDBL_DIG         15
#define LDBL_MIN_EXP     (-1021)
#define LDBL_MAX_EXP     1024
#define LDBL_MIN_10_EXP  (-307)
#define LDBL_MAX_10_EXP  308
#define LDBL_MAX         1.7976931348623157e+308L
#define LDBL_MIN         2.2250738585072014e-308L
#define LDBL_EPSILON     2.2204460492503131e-16L
#define LDBL_DECIMAL_DIG 17
#define LDBL_TRUE_MIN    4.9406564584124654e-324L
#define DECIMAL_DIG      17
#endif

/* radix and rounding */
#define FLT_RADIX        2
#define FLT_ROUNDS       1
#define FLT_EVAL_METHOD  0
#define FLT_HAS_SUBNORM  1
#define DBL_HAS_SUBNORM  1
#define LDBL_HAS_SUBNORM 1
#define FLT_TRUE_MIN     1.40129846e-45F
#define DBL_TRUE_MIN     4.9406564584124654e-324

#if defined __STDC_VERSION__ && __STDC_VERSION__ > 201710L
#define FLT_NORM_MAX     __FLT_NORM_MAX__
#define DBL_NORM_MAX     __DBL_NORM_MAX__
#define LDBL_NORM_MAX    LDBL_MAX
#define FLT_IS_IEC_60559  1
#define DBL_IS_IEC_60559  1
#define LDBL_IS_IEC_60559 1
#undef INFINITY
#define INFINITY         (__builtin_inff())
#undef NAN
#define NAN              (__builtin_nanf(""))
#define FLT_SNAN         (__builtin_nansf(""))
#define DBL_SNAN         (__builtin_nans(""))
#define LDBL_SNAN        (__builtin_nansl(""))
#define __STDC_VERSION_FLOAT_H__ 202311L
#endif

#endif /* GASTON_FLOAT_H */
