/* lsearch — lfind, which appends key if no element matches. */

extern void *memcpy(void *to, const void *from, unsigned long n);

void *lsearch(const void *key, void *base, unsigned long *n, unsigned long width,
              int (*compare)(const void *, const void *)) {
    char *p = base;
    for (unsigned long i = 0; i < *n; i++)
        if (!compare(key, p + i * width))
            return p + i * width;
    return memcpy(p + (*n)++ * width, key, width);
}
