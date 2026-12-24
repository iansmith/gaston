/* mkfifoat — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int mkfifoat(int fd, const char *path, unsigned int mode) {
    return (int)__syscall_ret(__sys_call(33, fd, (long)path, mode | 010000, 0, 0, 0));
}
