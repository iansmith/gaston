/* fchmod — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int fchmod(int fd, unsigned int mode) {
    return (int)__syscall_ret(__sys_call(52, fd, mode, 0, 0, 0, 0));
}
