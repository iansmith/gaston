/* futimens — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int futimens(int fd, const void *times) {
    return (int)__syscall_ret(__sys_call(88, fd, 0, (long)times, 0, 0, 0));
}
