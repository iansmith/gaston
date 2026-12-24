// gaston: same-as-gcc; gcc: "3"
/* gcc prints 3; gaston: syntax error at the parameter declarations after ")". */
#include <stdio.h>
static int add(a, b)
    int a;
    int b;
{
    return a + b;
}
int main(void) { printf("%d\n", add(1, 2)); return 0; }
