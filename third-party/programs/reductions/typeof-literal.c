// gaston: same-as-gcc; gcc: "6 9 12"
/* gcc prints "6 9 12"; gaston: "initializer: type has no size" for each of the
   three compound literals. The type name of a compound literal may contain
   typeof(expression), directly or through a typedef; the same type names are
   accepted in a declaration, in a cast and in sizeof. */
#include <stdio.h>
struct point { int x; double y; };
int main(void) {
    struct point *p = 0;
    int n = 5;
    typedef __typeof__(p->x) X;
    int *a = (__typeof__(p->x)[1]){n + 1};
    int *b = (X[1]){9};
    int c = (__typeof__(n)){12};
    printf("%d %d %d\n", *a, *b, c);
    return 0;
}
