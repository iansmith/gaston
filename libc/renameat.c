/* renameat — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int renameat(int oldfd, const char *old, int newfd, const char *new) {
    return (int)__syscall_ret(__sys_call(38, oldfd, (long)old, newfd, (long)new, 0, 0));
}
