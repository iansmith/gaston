/* sleep — the seconds left, if a signal ends it early. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);

unsigned int sleep(unsigned int seconds) {
    long time[2] = {seconds, 0};
    if (__sys_call(101, (long)time, (long)time, 0, 0, 0, 0)) /* nanosleep, which leaves what remains */
        return (unsigned int)time[0];
    return 0;
}
