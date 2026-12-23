/* __builtin_return_address(1) is where the caller returns to. */
extern int printf(const char *fmt, ...);

void *here, *above;

void inner(void) { above = __builtin_return_address(0 + 1); }
void outer(void) {
    here = __builtin_return_address(0);
    inner();
}

int main(void) {
    outer();
    printf("%d %d\n", above == here, above != 0);
    return 0;
}
