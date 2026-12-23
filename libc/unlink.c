/* unlink — unlinkat relative to the working directory, setting errno. */

extern int errno;
extern long __sys_unlinkat(long dirfd, const char *path, long flags);

int unlink(const char *path) {
    long r = __sys_unlinkat(-100, path, 0); /* -100: AT_FDCWD */
    if (r < 0) {
        errno = -r;
        return -1;
    }
    return 0;
}
