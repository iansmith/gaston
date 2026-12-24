/* linkat — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int linkat(int oldfd, const char *old, int newfd, const char *new, int flags) {
    return (int)__syscall_ret(__sys_call(37, oldfd, (long)old, newfd, (long)new, flags, 0));
}
