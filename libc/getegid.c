/* getegid — which cannot fail. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);

unsigned int getegid(void) {
    return (unsigned int)__sys_call(177, 0, 0, 0, 0, 0, 0);
}
