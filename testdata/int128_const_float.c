/* A 128-bit integer constant converted to float has a value of float, also
   where it is then used as a double: 2^128 - 1 rounds to 2^128, which float
   does not have, so the result is infinity, as it is at run time. */
int printf(const char *, ...);
typedef unsigned __int128 u128;
typedef __int128 i128;
#define UMAX (~(u128)0)
static float f[] = { (float)UMAX, (float)(UMAX >> 1), (float)(UMAX - (UMAX >> 25)), (float)(UMAX - (UMAX >> 24)), (float)(UMAX >> 104 << 104),
	(float)((i128)1 << 126), (float)-((i128)1 << 126), (float)(i128)(UMAX >> 1), (float)((i128)1 << 127), UMAX, -(float)UMAX };
static double d[] = { (double)UMAX, (double)(UMAX >> 1), (double)((i128)1 << 127), UMAX, (float)UMAX, (float)(UMAX >> 1), (float)(UMAX - (UMAX >> 24)),
	(float)(((u128)1 << 100) + 1), (float)(i128)-(((i128)1 << 100) + ((i128)1 << 76) + 1), -(float)UMAX, (float)UMAX > 3e38, (float)UMAX == 1.0f / 0 };
static float _Complex cf = UMAX;
int main(void) {
	volatile u128 umax = UMAX;
	volatile i128 smin = (i128)1 << 127;
	for (unsigned i = 0; i < sizeof f / sizeof f[0]; i++) printf("%g ", f[i]);
	printf("\n");
	for (unsigned i = 0; i < sizeof d / sizeof d[0]; i++) printf("%.17g ", d[i]);
	printf("\n%g %g\n", __real__ cf, __imag__ cf);
	float r[] = { (float)umax, (float)(umax >> 1), (float)(umax - (umax >> 25)), (float)(umax - (umax >> 24)), (float)smin, (float)(i128)(umax >> 1) };
	for (unsigned i = 0; i < sizeof r / sizeof r[0]; i++) printf("%g ", r[i]);
	printf("\n%.17g %.17g\n", (double)umax, (double)smin);
	return 0;
}
