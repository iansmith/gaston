/* calloc returns cleared memory, also for nothing, and refuses a product that
 * overflows. */
extern void *calloc(unsigned long n, unsigned long size);
extern int printf(const char *fmt, ...);

int main(void) {
    char *a = calloc(64, 4);
    int i, sum = 0;

    if (a == 0) return 1;
    for (i = 0; i < 256; i++)
        sum += a[i];
    printf("%d %d %d %d\n", sum, calloc(0, 4) != 0, calloc(4, 0) != 0,
           calloc((unsigned long)-1 / 2, 3) == 0);
    return 0;
}
