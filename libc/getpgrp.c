/* getpgrp — which cannot fail. */

extern long __sys_call(long n, long a, long b, long c, long d, long e, long f);

int getpgrp(void) {
    return (int)__sys_call(155, 0, 0, 0, 0, 0, 0);
}
