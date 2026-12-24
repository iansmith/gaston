// gaston: same-as-gcc; gcc: "0"; flags: -std=gnu17 -w
/* gcc 13 -std=gnu17 -w prints 0, and so does gaston since PR #109: the call to
 * the undeclared isatty is a warning in both. (It was an error in gaston; C99
 * and gcc 14 reject it.) */
#include <stdio.h>
int main(void) { printf("%d\n", isatty(99)); return 0; }
