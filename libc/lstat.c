/* lstat — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int lstat(const char *path, void *buf) {
    return (int)__syscall_ret(__sys_call(79, -100, (long)path, (long)buf, 0x100, 0, 0));
}
