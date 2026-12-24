/* truncate — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int truncate(const char *path, long length) {
    return (int)__syscall_ret(__sys_call(45, (long)path, length, 0, 0, 0, 0));
}
