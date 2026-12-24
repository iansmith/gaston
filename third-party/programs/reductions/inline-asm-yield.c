// gaston: compile-error "inline asm is not supported"; gcc: "done"
/* gcc prints "done"; gaston says "inline asm is not supported". It is how
 * curl 8.24's lib/easy_lock.h waits in a spin lock on __aarch64__, so libcurl
 * does not compile as shipped. */
#include <stdio.h>
int main(void) {
    __asm__ volatile("yield" ::: "memory");
    puts("done");
    return 0;
}
