/* rmdir — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int rmdir(const char *path) {
    return (int)__syscall_ret(__sys_call(35, -100, (long)path, 0x200, 0, 0, 0));
}
