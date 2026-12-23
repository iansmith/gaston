/* __builtin_return_address(0) is where the function returns to: the same for
 * one call site, different for another. */
extern int printf(const char *fmt, ...);

void *where(void) { return __builtin_return_address(0); }

int main(void) {
    void *at[2], *other;
    int i;
    for (i = 0; i < 2; i++)
        at[i] = where();
    other = where();
    printf("%d %d %d\n", at[0] == at[1], at[0] != other, at[0] != 0);
    return 0;
}
