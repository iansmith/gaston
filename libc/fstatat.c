/* fstatat — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int fstatat(int fd, const char *path, void *buf, int flags) {
    return (int)__syscall_ret(__sys_call(79, fd, (long)path, (long)buf, flags, 0, 0));
}
