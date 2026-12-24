/* symlink — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int symlink(const char *target, const char *path) {
    return (int)__syscall_ret(__sys_call(36, (long)target, -100, (long)path, 0, 0, 0));
}
