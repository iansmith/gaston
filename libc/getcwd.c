/* getcwd — as musl: a null buffer asks for one from malloc. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);
extern int errno;
extern unsigned long strlen(const char *s);
extern void *malloc(unsigned long size);
extern void *memcpy(void *to, const void *from, unsigned long n);

char *getcwd(char *buf, unsigned long size) {
    char own[4096];
    char *into = buf;
    if (!buf) {
        into = own;
        size = sizeof own;
    } else if (!size) {
        errno = 22; /* EINVAL */
        return 0;
    }
    long r = __syscall_ret(__sys_call(17, (long)into, size, 0, 0, 0, 0));
    if (r < 0)
        return 0;
    if (r == 0 || into[0] != '/') {
        errno = 2; /* ENOENT */
        return 0;
    }
    if (buf)
        return buf;
    char *copy = malloc(strlen(own) + 1);
    if (copy)
        memcpy(copy, own, strlen(own) + 1);
    return copy;
}
