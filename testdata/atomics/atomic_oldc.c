/* _Atomic in old C: a declaration without a type specifier is an _Atomic
   int, and the parameters of an old-style definition can be atomic; the
   function then takes its arguments as the promoted types, atomic too. The
   return type of a function keeps _Atomic in gcc. The test compares the
   output with gcc's. */
#include <stdio.h>
static _Atomic counter = 3;            /* implicit int */
_Atomic unsigned shared;
_Atomic total(a, b, c)                 /* returns int: the qualifier of a return type is dropped */
	_Atomic int a;
	_Atomic(long) b;
	_Atomic float c;
{
	a += 1; b <<= 2; c *= 2;
	return a + b + c;
}
static bump(p, n) _Atomic *p; { return *p += n; }
plain(x) _Atomic x; { return x++ + sizeof x; }
int main(void)
{
	_Atomic local = 4;
	_Atomic(int) other = 5;
	register _Atomic r = 6;
	printf("%d %d %d %d\n", counter, local, other, r);
	printf("%d %d %d\n", total(1, 2L, 3.5f), bump(&counter, 10), plain(7));
	printf("%d %d %d\n", _Generic(&counter, _Atomic int *: 1, int *: 2, default: 3), _Generic(&local, _Atomic int *: 1, int *: 2, default: 3),
		_Generic(total, int (*)(): 1, default: 2));
	shared--; counter ^= shared;
	printf("%u %d\n", shared, counter);
	return 0;
}
