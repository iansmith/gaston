// gaston: compile-error "inline asm is not supported"; gcc: "300000007"
/* gcc prints 300000007; gaston: inline asm is not supported. */
#include <stdio.h>
int main(void) {
    unsigned long long r, a = 0x1ffffffffULL, b = 3, c = 10;
    __asm__("umaddl %x0, %w1, %w2, %x3" : "=r"(r) : "r"(a), "r"(b), "r"(c));
    printf("%llx\n", r);
    return 0;
}
