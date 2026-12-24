/* pause — a ppoll of nothing, until a signal. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int pause(void) {
    return (int)__syscall_ret(__sys_call(73, 0, 0, 0, 0, 8, 0));
}
