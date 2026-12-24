/* The name of a built-in function that has no address, where its value is not
 * used: gcc accepts it (the name is not converted to a pointer there) and
 * evaluates nothing. */
int printf(const char *, ...);

static int calls;
static int count(void) { return ++calls; }

int main(void) {
    int x;
    (void)__builtin_trap;
    __builtin_trap;
    (__builtin_unreachable);
    (void)(void)__builtin_expect;
    (void)*__builtin_trap;
    (void)(count(), __builtin_trap);
    __builtin_trap, count();
    for (__builtin_trap; calls < 5; __builtin_unreachable, count())
        ;
    x = (__builtin_trap, count(), 40);
    ({ __builtin_trap; });
    x += ({ __builtin_unreachable; 2; });
    printf("%d %d\n", x, calls);
    return 0;
}
