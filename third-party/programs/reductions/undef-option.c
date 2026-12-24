// gaston: same-as-gcc; gcc: "not defined"; flags: -U__GNUC__; gcc-headers: musl
/* With -U__GNUC__ gcc prints "not defined"; gaston prints "defined": -U
 * defines the macro as empty instead of removing it. */
#include <stdio.h>
int main(void) {
#ifdef __GNUC__
    puts("defined");
#else
    puts("not defined");
#endif
    return 0;
}
