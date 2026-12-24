/* sync — which cannot fail. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);

void sync(void) {
    __sys_call(81, 0, 0, 0, 0, 0, 0);
}
