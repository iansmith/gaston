// gaston: same-as-gcc; gcc: "42 42"
/* gcc prints 42 42; gaston: syntax error, _Atomic is not a keyword. */
#include <stdio.h>
_Atomic int a = 42;
_Atomic(int) b = 42;
int main(void) { printf("%d %d\n", a, b); return 0; }
