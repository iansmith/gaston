/* dup3 — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int dup3(int old, int new, int flags) {
    return (int)__syscall_ret(__sys_call(24, old, new, flags, 0, 0, 0));
}
