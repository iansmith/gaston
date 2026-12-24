// gaston: same-as-gcc; gcc: "ok"
/* gcc prints ok; gaston: linker: undefined symbol __clear_cache. */
#include <stdio.h>
void __clear_cache(void *begin, void *end);
int main(void) {
    static char buf[64];
    __clear_cache(buf, buf + sizeof buf);
    puts("ok");
    return 0;
}
