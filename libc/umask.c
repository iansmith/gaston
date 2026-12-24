/* umask — which cannot fail. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);

unsigned int umask(unsigned int mask) {
    return (unsigned int)__sys_call(166, mask, 0, 0, 0, 0, 0);
}
