/* __putenv — put s, "name=value" with a name of length n, into the
 * environment; made is s if the library allocated it.  The array of environ
 * may be the kernel's or the program's own, so it is copied, never
 * reallocated, unless it is the one made here.  As musl's. */

extern char **environ;
extern void *malloc(unsigned long size);
extern void *realloc(void *p, unsigned long size);
extern void free(void *p);
extern int strncmp(const char *a, const char *b, unsigned long n);
extern void __env_replaced(char *old, char *made);

int __putenv(char *s, unsigned long n, char *made) {
    unsigned long i = 0;
    if (environ)
        for (char **e = environ; *e; e++, i++)
            if (!strncmp(s, *e, n + 1)) {
                char *old = *e;
                *e = s;
                __env_replaced(old, made);
                return 0;
            }
    static char **mine;
    char **more;
    if (environ == mine) {
        more = realloc(mine, (i + 2) * sizeof *more);
        if (!more)
            goto full;
    } else {
        more = malloc((i + 2) * sizeof *more);
        if (!more)
            goto full;
        for (unsigned long j = 0; j < i; j++)
            more[j] = environ[j];
        free(mine);
    }
    more[i] = s;
    more[i + 1] = 0;
    environ = mine = more;
    if (made)
        __env_replaced(0, made);
    return 0;
full:
    free(made);
    return -1;
}
