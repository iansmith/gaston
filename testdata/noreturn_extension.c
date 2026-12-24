// noreturn and its relatives are ordinary identifiers; _Noreturn is a function
// specifier and __extension__ a prefix of declarations and of expressions.
// No header of the C library is included: theirs define some of these names
// as macros.
#include <stdnoreturn.h>

noreturn void exit(int);
int printf(const char *, ...);

#undef noreturn /* <stdnoreturn.h> makes it _Noreturn: from here it is a name */

int noreturn = 3;
static int __noreturn = 4, __always_inline = 5;

struct names {
	int noreturn;
	char __noreturn__;
	long __BEGIN_DECLS, __END_DECLS;
};

static int sum(int noreturn, int __always_inline__) { return noreturn + 10 * __always_inline__; }

_Noreturn static void leave(int code);
static void _Noreturn leave(int code) {
	printf("leaving with %d\n", code);
	exit(code);
}

__extension__ typedef long long wide;
__extension__ static wide scaled(wide v) { return v * 1000000000LL; }
__extension__ struct pair {
	__extension__ union {
		int i;
		float f;
	};
	__extension__ wide w;
};
__extension__;

int main(void) {
	struct names n = {1, 2, 3, 4};
	__extension__ struct pair p = {{7}, 8};
	int a[__extension__ 2] = {5, 6};
	void *v = a;
	printf("%d %d %d\n", noreturn, __noreturn, __always_inline);
	printf("%d %d %ld %ld\n", n.noreturn, n.__noreturn__, n.__BEGIN_DECLS, n.__END_DECLS);
	printf("%d\n", sum(noreturn, __noreturn));
	printf("%lld %d %lld\n", scaled(3), p.i, p.w);
	// The operand is a cast expression: what follows it is not part of it.
	printf("%d %d %d\n", __extension__ a[0] + 1, -__extension__ a[1], __extension__ - a[1] * 2);
	printf("%d %d\n", __extension__ (int)sizeof(void), __extension__ ({ int t = a[0]; t * t; }));
	printf("%d\n", __extension__ ((char *)(v + 4) == (char *)&a[1]));
	for (__extension__ int i = 0; i < 2; __extension__ i++)
		__extension__ noreturn += a[i];
	printf("%d\n", noreturn);
	if (noreturn)
		leave(noreturn - 14);
	return 1;
}
