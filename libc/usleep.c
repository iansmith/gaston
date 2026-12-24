/* usleep — setting errno. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int usleep(unsigned int usec) {
    long time[2] = {usec / 1000000, usec % 1000000 * 1000L};
    return (int)__syscall_ret(__sys_call(101, (long)time, (long)time, 0, 0, 0, 0));
}
