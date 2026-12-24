/* geteuid — which cannot fail. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);

unsigned int geteuid(void) {
    return (unsigned int)__sys_call(175, 0, 0, 0, 0, 0, 0);
}
