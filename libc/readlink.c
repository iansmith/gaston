/* readlink — setting errno.  Into no room it reads nothing, as musl does. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

long readlink(const char *path, char *buf, unsigned long size) {
    char none[1];
    int empty = !size;
    if (empty) {
        buf = none;
        size = 1;
    }
    long r = __syscall_ret(__sys_call(78, -100, (long)path, (long)buf, size, 0, 0));
    return empty && r > 0 ? 0 : r;
}
