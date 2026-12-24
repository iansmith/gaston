/* A definition in the old style of a function that gcc has built in. If it is
 * the program's first declaration of the name, gcc discards the built-in
 * function and the calls after it are calls of the program's function; if the
 * program declared the name before, the function stays built in and gcc
 * expands the calls, whatever the definition does. By its __builtin_ name the
 * operation is always there. */
int printf(const char *, ...);

int abs(a) { return a + 1; }

long labs();
long labs(a) long a; { return a + 100; }

long long llabs(a, b) long long a; int b; { return a + b; }

int before(int a) { return (int)imaxabs(a); }
long imaxabs(a) long a; { return a + 1000; }
int after(int a) { return (int)imaxabs(a); }

int main(void) {
    volatile int v = -4;
    volatile long lv = -5;
    volatile long long llv = -6;
    printf("%d %d\n", abs(-4), abs(v));
    printf("%ld %ld\n", labs(-5L), labs(lv));
    printf("%lld %lld\n", llabs(-6LL, 2), llabs(llv, 2));
    printf("%d %d\n", before(-7), after(-7));
    printf("%d %ld %lld\n", __builtin_abs(v), __builtin_labs(lv), __builtin_llabs(llv));
    return 0;
}
