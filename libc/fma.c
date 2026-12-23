/* fma.c — x * y + z, rounded once.
 *
 * picolibc's log, pow, tgamma and others call fma. Its own fma.c emulates the
 * operation; AArch64 has an instruction for it, which the builtins are.
 */

double fma(double x, double y, double z) { return __builtin_fma(x, y, z); }

float fmaf(float x, float y, float z) { return __builtin_fmaf(x, y, z); }

long double fmal(long double x, long double y, long double z) {
    return __builtin_fmal(x, y, z);
}
