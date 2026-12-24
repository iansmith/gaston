// gaston: same-as-gcc; gcc: "300000007"
/* gaston said "inline asm is not supported". It is xxHash 0.8.2's
 * XXH_mult32to64_add64. */
#include <stdio.h>
int main(void) {
    unsigned long long r, a = 0x1ffffffffULL, b = 3, c = 10;
    __asm__("umaddl %x0, %w1, %w2, %x3" : "=r"(r) : "r"(a), "r"(b), "r"(c));
    printf("%llx\n", r);
    return 0;
}
