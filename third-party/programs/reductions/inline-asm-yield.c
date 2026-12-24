// gaston: same-as-gcc; gcc: "done"
/* gaston said "inline asm is not supported". It is how curl 8.24's
 * lib/easy_lock.h waits in a spin lock on __aarch64__, so libcurl did not
 * compile as shipped. */
#include <stdio.h>
int main(void) {
    __asm__ volatile("yield" ::: "memory");
    puts("done");
    return 0;
}
