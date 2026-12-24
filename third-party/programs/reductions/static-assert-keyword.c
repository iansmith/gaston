// gaston: same-as-gcc; gcc: "7"
/* Fixed: the keywords of each standard are gcc's (keywords.go). It was:
 * static_assert is a keyword only from C23. Before it, without <assert.h>, it
 * is an ordinary identifier: gcc 13 (-std=c99, c11, gnu17) compiles this and it
 * prints "7"; gaston said "syntax error". The other way round, gaston accepted
 * static_assert(1, "") without <assert.h> and gcc does not, so gnulib's
 * configure found "a keyword" (HAVE_C_STATIC_ASSERT) in GNU sed 4.9. */
#include <stdio.h>
int main(void) {
    int static_assert = 7;
    printf("%d\n", static_assert);
    return 0;
}
