/* fcntl — setting errno.  F_GETOWN answers a process group as a negative
 * number, which the raw call cannot tell from an error, so it is asked with
 * F_GETOWN_EX as musl asks it. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int fcntl(int fd, int cmd, unsigned long arg) {
    if (cmd == 9) { /* F_GETOWN */
        int owner[2]; /* struct f_owner_ex: type, pid */
        long r = __sys_call(25, fd, 16, (long)owner, 0, 0, 0);
        if (r)
            return (int)__syscall_ret(r);
        return owner[0] == 2 ? -owner[1] : owner[1]; /* F_OWNER_PGRP */
    }
    return (int)__syscall_ret(__sys_call(25, fd, cmd, arg, 0, 0, 0));
}
