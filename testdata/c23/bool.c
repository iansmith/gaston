/* bool, true and false as keywords. */
#include <stdio.h>
#include <stdbool.h>
#if true && !false && __bool_true_false_are_defined
#define T "bool"
#endif
#ifdef bool
#error bool
#endif
struct s { bool a : 1; bool b; bool *p; };
static bool neg(bool b) { return !b; }
static int kind(int n) { switch (n) { case true: return 1; case false: return 2; } return 3; }
enum { E = true, F };
static bool arr[true + 1] = { true, 5 };
_Static_assert(_Generic(true, bool: 1, default: 0) && _Generic(false, _Bool: 1, default: 0) && _Generic(+true, int: 1) && _Generic(!true, int: 1));
_Static_assert(sizeof(true) == 1 && sizeof(bool) == 1 && true == 1 && !false && ~false == -1 && -true == -1);
int main(void)
{
	struct s s = { true, 7, arr };
	void *p = (void *)(long)false;
	unsigned long big = true + 1ul;
	long shift = true << 5;
	__auto_type x = true;
	_Atomic bool at = false;
	const bool cb = 0.5;
	bool (*fp)(bool) = neg;
	at |= true;
	x += 5;
	printf("%s %d %d %d %d\n", T, s.a, s.b, s.p[1], p == 0);
	printf("%d %d %d %d %d\n", neg(3), fp(false), kind(1), kind(0), kind(2));
	printf("%d %d %lu %ld %d %d %d\n", E, F, big, shift, x, at, cb);
	printf("%d %f %d\n", true ? 4 : 5, true + 0.5, (int)sizeof(false ? true : false));
	return true && !false ? 0 : 1;
}
