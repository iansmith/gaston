/* write as POSIX has it: -1 and errno where the kernel returns an error. The
 * linker supplies __sys_write, the call itself. A file of its own, so that a
 * program's write is linked as before. */

extern int errno;
extern long __sys_write(int fd, const void *buf, unsigned long count);

long write(int fd, const void *buf, unsigned long count)
{
    long r = __sys_write(fd, buf, count);
    if ((unsigned long)r > -4096UL) {
        errno = (int)-r;
        return -1;
    }
    return r;
}
