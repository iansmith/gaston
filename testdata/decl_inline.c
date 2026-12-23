int printf(const char *, ...);

/* An inline definition without an external one serves the calls in this file. */
inline int half(int x) { static const char me[] = "half"; return x > 1 ? half(x - 2) + 1 : me[4]; }
inline __attribute__((always_inline)) int quarter(int x) { return half(half(x)); }
extern inline __attribute__((gnu_inline)) int gnu(int x) { return -x; }
extern inline __attribute__((gnu_inline)) int replaced(int x) { return -x; }
int replaced(int x) { return x; }

int main(void) {
    printf("%d %d %d %d\n", half(9), quarter(17), gnu(5), replaced(5));
    return 0;
}
