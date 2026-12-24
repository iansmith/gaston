// gaston: prints "2 no 0"; gcc: "2 1 0"
/* gcc prints "2 1 0" ("2 no 0" through the musl-gcc wrapper, which does not
   find the header); gaston prints "no no no". gcc predefines __GCC_IEC_559
   (2: IEEE 754 arithmetic with exceptions and rounding modes) and
   __FLT_EVAL_METHOD__, and it includes the C library's <stdc-predef.h> before
   the first line of every file, which in glibc and in musl defines
   __STDC_IEC_559__. A program that asks "#if defined(__STDC_IEC_559__) ||
   defined(__GCC_IEC_559)" before it relies on the layout of a double takes its
   fallback, or leaves the code out, under gaston. */
#include <stdio.h>
int main(void) {
#ifdef __GCC_IEC_559
    printf("%d ", __GCC_IEC_559);
#else
    printf("no ");
#endif
#ifdef __STDC_IEC_559__
    printf("%d ", __STDC_IEC_559__);
#else
    printf("no ");
#endif
#ifdef __FLT_EVAL_METHOD__
    printf("%d\n", __FLT_EVAL_METHOD__);
#else
    printf("no\n");
#endif
    return 0;
}
