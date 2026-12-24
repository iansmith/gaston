// gaston: compile-error "inline asm is not supported"; gcc: "1 0"
/* gcc prints "1 0"; gaston says "inline asm is not supported". It is add_ssaaaa
 * of GMP's longlong.h on __aarch64__, which src/factor.c of GNU coreutils 9.5
 * uses, so coreutils does not build as shipped (-DUSE_LONGLONG_H=0 is its
 * switch for portable code). */
#include <stdio.h>
int main(void) {
    unsigned long hi, lo;
    __asm__("adds\t%1, %x4, %5\n\tadc\t%0, %x2, %x3"
            : "=r"(hi), "=&r"(lo)
            : "rZ"(0UL), "rZ"(0UL), "%r"(~0UL), "rI"(1UL) : "cc");
    printf("%lu %lu\n", hi, lo);
    return 0;
}
