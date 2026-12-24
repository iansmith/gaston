/* pwrite — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

long pwrite(int fd, const void *buf, unsigned long count, long at) {
    return __syscall_ret(__sys_call(68, fd, (long)buf, count, at, 0, 0));
}
