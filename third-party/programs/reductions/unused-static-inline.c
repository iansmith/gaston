// gaston: same-as-gcc; gcc: "ok"
/* gcc -O0 links this and prints "ok"; gaston: "linker: undefined symbols:
   'missing'". gcc compiles a static function that is declared inline only if
   something that it compiles refers to it, so a header may define one that
   calls a function of another part of the program, and a file that includes
   the header without calling it needs no such function: dash's parser.h does
   that, and mksyntax.c, a program of one file, includes it. Fixed by the
   commit that adds this file (ondemand.go). */
#include <stdio.h>
int missing(void);
static inline int from_a_header(void) { return missing(); }
int main(void) {
    puts("ok");
    return 0;
}
