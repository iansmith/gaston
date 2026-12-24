/* link — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int link(const char *old, const char *new) {
    return (int)__syscall_ret(__sys_call(37, -100, (long)old, -100, (long)new, 0, 0));
}
