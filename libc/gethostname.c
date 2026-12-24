/* gethostname — the node name of uname, cut to fit. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);
extern long __syscall_ret(long r);

int gethostname(char *name, unsigned long size) {
    char uts[6][65];
    if (__syscall_ret(__sys_call(160, (long)uts, 0, 0, 0, 0, 0)))
        return -1;
    unsigned long i;
    if (size > 65)
        size = 65;
    for (i = 0; i < size && (name[i] = uts[1][i]); i++)
        ;
    if (i && i == size)
        name[i - 1] = 0;
    return 0;
}
