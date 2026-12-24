/* openat — setting errno.  The mode is read only with O_CREAT or O_TMPFILE. */

extern long __sys_openat(long dirfd, const char *path, long flags, long mode);
extern long __syscall_ret(long r);

int openat(int dirfd, const char *path, int flags, unsigned int mode) {
    return (int)__syscall_ret(__sys_openat(dirfd, path, flags, mode));
}
