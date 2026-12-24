/* fchown — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int fchown(int fd, unsigned int uid, unsigned int gid) {
    return (int)__syscall_ret(__sys_call(55, fd, uid, gid, 0, 0, 0));
}
