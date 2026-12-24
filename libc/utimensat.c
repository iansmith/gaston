/* utimensat — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int utimensat(int fd, const char *path, const void *times, int flags) {
    return (int)__syscall_ret(__sys_call(88, fd, (long)path, (long)times, flags, 0, 0));
}
