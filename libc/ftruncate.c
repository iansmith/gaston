/* ftruncate — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int ftruncate(int fd, long length) {
    return (int)__syscall_ret(__sys_call(46, fd, length, 0, 0, 0, 0));
}
