/* alarm — the real-time timer, once.  Answers the seconds that were left. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);

unsigned int alarm(unsigned int seconds) {
    long set[4] = {0, 0, seconds, 0}, old[4] = {0, 0, 0, 0};
    __sys_call(103, 0, (long)set, (long)old, 0, 0, 0); /* setitimer, ITIMER_REAL */
    return (unsigned int)(old[2] + !!old[3]);
}
