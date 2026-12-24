/* getuid — which cannot fail. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);

unsigned int getuid(void) {
    return (unsigned int)__sys_call(174, 0, 0, 0, 0, 0, 0);
}
