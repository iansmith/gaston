/* mknod — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int mknod(const char *path, unsigned int mode, unsigned long dev) {
    return (int)__syscall_ret(__sys_call(33, -100, (long)path, mode, dev, 0, 0));
}
