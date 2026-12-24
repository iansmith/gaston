/* unsetenv — as musl's. */

extern int errno;
extern char **environ;
extern int strncmp(const char *a, const char *b, unsigned long n);
extern void __env_replaced(char *old, char *made);

int unsetenv(const char *name) {
    unsigned long n = 0;
    while (name && name[n] && name[n] != '=')
        n++;
    if (!n || name[n]) {
        errno = 22; /* EINVAL */
        return -1;
    }
    if (environ) {
        char **to = environ;
        for (char **e = environ; *e; e++)
            if (!strncmp(name, *e, n) && (*e)[n] == '=')
                __env_replaced(*e, 0);
            else
                *to++ = *e;
        *to = 0;
    }
    return 0;
}
