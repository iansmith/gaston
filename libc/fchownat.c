/* fchownat — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int fchownat(int fd, const char *path, unsigned int uid, unsigned int gid, int flags) {
    return (int)__syscall_ret(__sys_call(54, fd, (long)path, uid, gid, flags, 0));
}
