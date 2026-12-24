/* kill as POSIX has it: -1 and errno where the kernel returns an error. The
 * linker supplies __sys_kill, the call itself. A file of its own, so that a
 * program's kill is linked as before. */

extern int errno;
extern long __sys_kill(int pid, int sig);

int kill(int pid, int sig)
{
    long r = __sys_kill(pid, sig);
    if ((unsigned long)r > -4096UL) {
        errno = (int)-r;
        return -1;
    }
    return r;
}
