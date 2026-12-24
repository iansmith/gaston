// gaston: same-as-gcc; gcc: "42"
/* gcc prints 42; gaston -nostdinc (as with musl): <stdatomic.h> not found. */
#include <stdio.h>
#include <stdatomic.h>
int main(void) {
    atomic_int n = 40;
    atomic_fetch_add(&n, 2);
    printf("%d\n", atomic_load(&n));
    return 0;
}
