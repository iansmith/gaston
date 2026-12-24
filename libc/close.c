/* close as POSIX has it: -1 and errno where the kernel returns an error. The
 * linker supplies __sys_close, the call itself. A file of its own, so that a
 * program's close is linked as before. */

extern int errno;
extern long __sys_close(int fd);

int close(int fd)
{
    long r = __sys_close(fd);
    if (r == -4) /* EINTR: the descriptor is closed all the same */
        return 0;
    if ((unsigned long)r > -4096UL) {
        errno = (int)-r;
        return -1;
    }
    return r;
}
