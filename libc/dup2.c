/* dup2 — setting errno.  dup3 refuses equal descriptors, which dup2 leaves be. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int dup2(int old, int new) {
    if (old == new) {
        long r = __sys_call(25, old, 1, 0, 0, 0, 0); /* F_GETFD */
        return r < 0 ? (int)__syscall_ret(r) : new;
    }
    return (int)__syscall_ret(__sys_call(24, old, new, 0, 0, 0, 0));
}
