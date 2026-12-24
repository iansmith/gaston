// gaston: same-as-gcc; gcc: "1 7 7 7"
/* gcc prints 1 7 7 7; gaston: syntax error at "...". */
#include <stdio.h>
int main(void) {
    static const int t[4] = { 1, [1 ... 3] = 7 };
    printf("%d %d %d %d\n", t[0], t[1], t[2], t[3]);
    return 0;
}
