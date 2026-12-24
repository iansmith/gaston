// gaston: same-as-gcc; gcc: "0"; flags: -std=gnu17 -w
/* gcc 13 -std=gnu17 -w prints 0; gaston: implicit declaration of function
 * 'isatty'.  (C99 and gcc 14 reject it too.) */
#include <stdio.h>
int main(void) { printf("%d\n", isatty(99)); return 0; }
