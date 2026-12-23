/* open — openat relative to the working directory, setting errno. */

extern int errno;
extern long __sys_openat(long dirfd, const char *path, long flags, long mode);

int open(const char *path, int flags, int mode) {
    long r = __sys_openat(-100, path, flags, mode); /* -100: AT_FDCWD */
    if (r < 0) {
        errno = -r;
        return -1;
    }
    return r;
}
