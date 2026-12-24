/* lfind — the first of *n elements of size width that compares equal to key. */

void *lfind(const void *key, const void *base, unsigned long *n, unsigned long width,
            int (*compare)(const void *, const void *)) {
    const char *p = base;
    for (unsigned long i = 0; i < *n; i++)
        if (!compare(key, p + i * width))
            return (void *)(p + i * width);
    return 0;
}
