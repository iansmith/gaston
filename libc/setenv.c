/* setenv — as musl's. */

extern int errno;
extern char *getenv(const char *name);
extern void *malloc(unsigned long size);
extern unsigned long strlen(const char *s);
extern void *memcpy(void *to, const void *from, unsigned long n);
extern int __putenv(char *s, unsigned long n, char *made);

int setenv(const char *name, const char *value, int overwrite) {
    unsigned long n = 0;
    while (name && name[n] && name[n] != '=')
        n++;
    if (!n || name[n]) {
        errno = 22; /* EINVAL */
        return -1;
    }
    if (!overwrite && getenv(name))
        return 0;
    unsigned long v = strlen(value);
    char *s = malloc(n + v + 2);
    if (!s)
        return -1;
    memcpy(s, name, n);
    s[n] = '=';
    memcpy(s + n + 1, value, v + 1);
    return __putenv(s, n, s);
}
