/* getsid — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int getsid(int pid) {
    return (int)__syscall_ret(__sys_call(156, pid, 0, 0, 0, 0, 0));
}
