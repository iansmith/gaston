// gaston: same-as-gcc; gcc: "1 2 4 8 16 8 fffffffffffffffe0000000000000001"
/* gcc prints "1 2 4 8 16 8 fffffffffffffffe0000000000000001", and so does
   gaston since PR #108. It was: "attribute 'mode' is not supported, and the
   program means something else without it" for each of the six typedefs
   (before batch 29 the attribute was ignored, and the product below lost its
   upper half without a word). The
   modes are the integer widths: QI, HI, SI, DI, TI are 1, 2, 4, 8 and 16
   bytes, word and pointer are 8. Libraries that want a 128-bit product
   without naming __int128 write the TI form. */
#include <stdio.h>
typedef int q __attribute__((mode(QI)));
typedef int h __attribute__((__mode__(__HI__)));
typedef int s __attribute__((mode(SI)));
typedef unsigned d __attribute__((mode(DI)));
typedef unsigned long t __attribute__((mode(TI)));
typedef int w __attribute__((mode(__word__)));
int main(void) {
    t x = (t)0xffffffffffffffffUL * 0xffffffffffffffffUL;
    printf("%d %d %d %d %d %d %016lx%016lx\n", (int)sizeof(q), (int)sizeof(h), (int)sizeof(s), (int)sizeof(d),
           (int)sizeof(t), (int)sizeof(w), (unsigned long)(x >> 64), (unsigned long)x);
    return 0;
}
