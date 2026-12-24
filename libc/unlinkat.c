/* unlinkat — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int unlinkat(int fd, const char *path, int flags) {
    return (int)__syscall_ret(__sys_call(35, fd, (long)path, flags, 0, 0, 0));
}
