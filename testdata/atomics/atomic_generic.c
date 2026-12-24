/* _Generic and typeof with _Atomic. The controlling expression of _Generic is
   converted as a value is, so it never has an atomic type and an association
   of atomic type matches nothing; behind a pointer the qualifier counts, and
   compatible types are told apart by it. typeof of an lvalue keeps it, typeof
   of a value has none. The test compares the output with gcc's. */
#include <stdio.h>
struct pair { int a, b; };
typedef _Atomic int aint;
static _Atomic int n;
static const _Atomic int cn = 1;
static volatile _Atomic long vl;
static _Atomic(int *) ap;
static _Atomic int *pa;
static _Atomic struct pair sp;
static _Atomic float af;
static _Atomic float _Complex fc;
static _Atomic double _Complex dc;
static _Atomic int arr[3];
static aint td;
static _Atomic int fn(void) { return 1; }
static long takes(_Atomic int a) { return a; }
#define PK(e) _Generic(e, int *: 1, _Atomic int *: 2, const int *: 3, const _Atomic int *: 4, volatile _Atomic long *: 5, _Atomic(int *) *: 6, _Atomic int **: 7, \
	_Atomic struct pair *: 8, struct pair *: 9, _Atomic float *: 10, float *: 11, _Atomic float _Complex *: 12, float _Complex *: 13, \
	_Atomic double _Complex *: 14, double _Complex *: 15, _Atomic int (*)[3]: 16, int (*)[3]: 17, default: 0)
#define VK(e) _Generic(e, int: 1, long: 2, int *: 3, _Atomic int *: 4, struct pair: 5, float: 6, float _Complex: 7, double _Complex: 8, double: 9, default: 0)
int main(void)
{
	/* the controlling expression is converted as a value is: no qualifier is left */
	printf("values %d %d %d %d %d %d %d %d %d %d\n", VK(n), VK(cn), VK(vl), VK(ap), VK(pa), VK(sp), VK(af), VK(fc), VK(td), VK(arr));
	printf("more %d %d %d %d %d %d\n", VK(n + 1), VK(af * 2), VK(fc * 2.0), VK(fn()), VK((_Atomic int)2), VK(arr[1]));
	/* an association of atomic type matches no value */
	printf("atomic association %d %d\n", _Generic(n, _Atomic int: 1, int: 2, default: 3), _Generic(fc, _Atomic float _Complex: 1, default: 3));
	/* the type a pointer points to keeps it */
	printf("pointers %d %d %d %d %d %d %d %d %d %d %d\n", PK(&n), PK(&cn), PK(&vl), PK(&ap), PK(&pa), PK(&sp), PK(&af), PK(&fc), PK(&dc), PK(&arr), PK(&td));
	printf("elements %d %d %d %d\n", PK(arr), PK(&arr[2]), PK(pa), PK(ap));
	/* gcc keeps _Atomic in the type of a function, on the return type and on a
	   parameter, where every other qualifier is dropped */
	printf("functions %d %d %d\n", _Generic(fn, int (*)(void): 1, _Atomic int (*)(void): 2, default: 3),
		_Generic(&takes, long (*)(int): 1, long (*)(_Atomic int): 2, default: 3), _Generic(takes, long (*)(const _Atomic int): 2, default: 3));
	{
		__typeof__(n) t1; __typeof__(fc) t2; __typeof__(dc) t3; __typeof__(&n) t4; __typeof__(sp) t5;
		__typeof__((void)0, n) v1; __typeof__((void)0, fc) v2; __typeof__(n + 0) v3; __typeof__(+fc) v4; __typeof__(arr) t6;
		__typeof__(_Atomic int) t7; __typeof__(aint) t8; _Atomic __typeof__(1.0f + 2.0fi) t9; __typeof__(cn) *t10; __typeof__(*pa) t11;
		printf("typeof %d %d %d %d %d\n", PK(&t1), PK(&t2), PK(&t3), PK(t4), PK(&t5));
		printf("typeof values %d %d %d %d %d\n", PK(&v1), PK(&v2), PK(&v3), PK(&v4), PK(&t6));
		printf("typeof types %d %d %d %d %d\n", PK(&t7), PK(&t8), PK(&t9), PK(t10), PK(&t11));
		printf("sizes %d %d\n", (int)sizeof t3, (int)_Alignof(__typeof__(dc)));
	}
	return 0;
}
