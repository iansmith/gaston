/* symlinkat — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int symlinkat(const char *target, int fd, const char *path) {
    return (int)__syscall_ret(__sys_call(36, (long)target, fd, (long)path, 0, 0, 0));
}
