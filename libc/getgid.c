/* getgid — which cannot fail. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);

unsigned int getgid(void) {
    return (unsigned int)__sys_call(176, 0, 0, 0, 0, 0, 0);
}
