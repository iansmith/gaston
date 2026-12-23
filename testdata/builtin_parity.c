/* __builtin_parity is the number of one bits, modulo 2. */
extern int printf(const char *fmt, ...);

int main(void) {
    volatile int m = -1, seven = 7;
    volatile long big = 0x100000001L;
    printf("%d %d %d %d\n", __builtin_parity(seven), __builtin_parity(m),
           __builtin_parityl(big), __builtin_parityll(big + 2));
    return 0;
}
