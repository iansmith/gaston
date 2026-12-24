/* mkdir — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int mkdir(const char *path, unsigned int mode) {
    return (int)__syscall_ret(__sys_call(34, -100, (long)path, mode, 0, 0, 0));
}
