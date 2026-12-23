/* __builtin_clrsb counts the bits after the sign bit that repeat it. */
extern int printf(const char *fmt, ...);

int main(void) {
    volatile int z = 0, m = -1, one = 1, neg = -2, min = -2147483647 - 1;
    volatile long l = 1;
    printf("%d %d %d %d %d\n", __builtin_clrsb(z), __builtin_clrsb(m),
           __builtin_clrsb(one), __builtin_clrsb(neg), __builtin_clrsb(min));
    printf("%d %d\n", __builtin_clrsbl(l), __builtin_clrsbll(-l));
    return 0;
}
