/* __syscall_ret — a raw system call's result as the C library returns it. */

extern int errno;

long __syscall_ret(long r) {
    if ((unsigned long)r > -4096UL) {
        errno = (int)-r;
        return -1;
    }
    return r;
}
