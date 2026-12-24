/* chown — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int chown(const char *path, unsigned int uid, unsigned int gid) {
    return (int)__syscall_ret(__sys_call(54, -100, (long)path, uid, gid, 0, 0));
}
