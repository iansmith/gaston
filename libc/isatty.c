/* isatty — whether fd is a terminal: one has a window size. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern int errno;

int isatty(int fd) {
    unsigned short size[4];
    long r = __sys_call(29, fd, 0x5413, (long)size, 0, 0, 0); /* TIOCGWINSZ */
    if (r == 0)
        return 1;
    errno = r == -9 ? 9 : 25; /* EBADF, else ENOTTY */
    return 0;
}
