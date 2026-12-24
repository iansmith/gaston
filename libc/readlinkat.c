/* readlinkat — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

long readlinkat(int fd, const char *path, char *buf, unsigned long size) {
    return __syscall_ret(__sys_call(78, fd, (long)path, (long)buf, size, 0, 0));
}
