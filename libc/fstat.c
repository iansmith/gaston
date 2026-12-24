/* fstat — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int fstat(int fd, void *buf) {
    return (int)__syscall_ret(__sys_call(80, fd, (long)buf, 0, 0, 0, 0));
}
