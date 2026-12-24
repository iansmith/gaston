/* lseek as POSIX has it: -1 and errno where the kernel returns an error. The
 * linker supplies __sys_lseek, the call itself. A file of its own, so that a
 * program's lseek is linked as before. */

extern int errno;
extern long __sys_lseek(int fd, long offset, int whence);

long lseek(int fd, long offset, int whence)
{
    long r = __sys_lseek(fd, offset, whence);
    if ((unsigned long)r > -4096UL) {
        errno = (int)-r;
        return -1;
    }
    return r;
}
