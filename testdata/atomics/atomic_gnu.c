/* The GNU extensions __auto_type and "x ?: y" with _Atomic operands.
   __auto_type takes the type of its initializer as a value, so without
   _Atomic (and without const), unless the declaration says _Atomic itself;
   "x ?: y" reads x once, atomically. The test compares the output with
   gcc's. */
#include <stdio.h>
struct pair { int a, b; };
static _Atomic int n = 5;
static const _Atomic int cn = 6;
static _Atomic long zero;
static _Atomic(int *) ap;
static _Atomic struct pair sp = {1, 2};
static _Atomic float af = 1.5f;
static _Atomic float _Complex fc;
static _Atomic _Bool flag;
static int plain = 9;
static int calls;
static _Atomic int *next(void) { calls++; return &n; }
#define PK(e) _Generic(e, int *: 1, _Atomic int *: 2, const int *: 3, const _Atomic int *: 4, long *: 5, _Atomic long *: 6, \
	_Atomic(int *) *: 7, int **: 8, _Atomic struct pair *: 9, struct pair *: 10, _Atomic float *: 11, float *: 12, \
	_Atomic float _Complex *: 13, float _Complex *: 14, _Atomic _Bool *: 15, _Bool *: 16, default: 0)
#define VK(e) _Generic(e, int: 1, long: 2, int *: 3, _Atomic int *: 4, float: 6, float _Complex: 7, _Bool: 8, double: 9, default: 0)
int main(void)
{
	/* __auto_type: the type of the initializer as a value */
	__auto_type a1 = n;
	__auto_type a2 = cn;
	__auto_type a3 = ap;
	__auto_type a4 = sp;
	__auto_type a5 = af;
	__auto_type a6 = fc;
	__auto_type a7 = flag;
	__auto_type a8 = &n;
	__auto_type a9 = zero;
	const __auto_type a10 = n;
	_Atomic __auto_type a11 = plain;
	_Atomic __auto_type a12 = n;
	printf("auto %d %d %d %d %d %d %d %d %d %d %d %d\n", PK(&a1), PK(&a2), PK(&a3), PK(&a4), PK(&a5), PK(&a6), PK(&a7), PK(a8), PK(&a9), PK(&a10), PK(&a11), PK(&a12));
	a1++; a11 += 2; a12 *= 3;
	printf("auto values %d %d %d %d %d %g\n", a1, a2, a4.b, a11, a12, a5);

	/* x ?: y: x is read once, as a value */
	printf("elvis types %d %d %d %d %d %d\n", VK(n ?: 1), VK(zero ?: n), VK(n ?: zero), VK(af ?: n), VK(flag ?: n), VK(ap ?: &plain));
	printf("elvis values %d %ld %ld %g %d %d\n", n ?: 1, zero ?: n, (long)(n ?: zero), af ?: n, flag ?: n, *(ap ?: &plain));
	zero = 0; n = 7;
	printf("elvis once %d", *next() ?: -1);
	printf(" %d\n", calls);
	n = 0;
	printf("elvis zero %d %ld %d\n", n ?: 42, zero ?: 43L, (n ?: zero) ? 1 : 2);
	printf("elvis fc %d\n", VK(fc ?: 1));
	n ?: (n = 3);
	zero = n++ ?: 100;
	printf("elvis side effects %d %ld\n", n, zero);
	return 0;
}
