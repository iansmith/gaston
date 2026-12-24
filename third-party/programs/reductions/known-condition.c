// gaston: same-as-gcc; gcc: "3 1"
/* gcc -O0 links this and prints "3 1"; gaston: "linker: undefined symbols:
   'missing'". gcc folds "x && 0" although it is not a constant expression and
   does not compile what it excludes, so a program can choose among functions
   that exist on one system only with "if (err != OK && HAS_THIS) err = this();"
   where HAS_THIS is 0 or 1. Fixed by the commit that adds this file
   (deadcode.go), and for "switch (x && 0)" by the one after it. */
#include <stdio.h>
#define HAS_THIS (sizeof("") == 2) /* 0 */
int missing(void);
int main(int argc, char **argv) {
    int err = argc + 2, n = 0;
    if ((err != 0) && HAS_THIS) err = missing();
    if (argc || 1) n++; else n = missing();
    printf("%d %d\n", err, n);
    return 0;
}
