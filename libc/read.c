/* read as POSIX has it: -1 and errno where the kernel returns an error. The
 * linker supplies __sys_read, the call itself. A file of its own, so that a
 * program's read is linked as before. */

extern int errno;
extern long __sys_read(int fd, void *buf, unsigned long count);

long read(int fd, void *buf, unsigned long count)
{
    long r = __sys_read(fd, buf, count);
    if ((unsigned long)r > -4096UL) {
        errno = (int)-r;
        return -1;
    }
    return r;
}
