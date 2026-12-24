/* faccessat — setting errno.  Flags need faccessat2. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int faccessat(int fd, const char *path, int mode, int flags) {
    return (int)__syscall_ret(flags ? __sys_call(439, fd, (long)path, mode, flags, 0, 0)
                                    : __sys_call(48, fd, (long)path, mode, 0, 0, 0));
}
