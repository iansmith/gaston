// The absolute value functions under declarations that are not the library's
// but that gcc takes for its built-in functions all the same: the types have
// the representation of the library's. The call is the operation, in the
// types of the declaration: the argument is converted to the parameter, and
// the absolute value is that of the type of the result, which for an unsigned
// type is the value itself. No function of these names is defined here: were
// one called, the program would not link.
#include <stdio.h>

unsigned abs(unsigned);
unsigned long labs(unsigned long);
unsigned long long llabs(long long);
long long imaxabs(unsigned long);

#define T(e) _Generic(e, int: "int", unsigned: "unsigned", long: "long", unsigned long: "unsigned long", \
	long long: "long long", unsigned long long: "unsigned long long", default: "other")

unsigned gu = abs(-3);
long long gi = imaxabs(-11);

int main(void) {
	volatile unsigned u = 4294967293u;
	volatile unsigned long ul = -5UL;
	volatile long long ll = -7;
	volatile int i = -3;
	volatile long l = -9;
	printf("%s %u %d\n", T(abs(u)), abs(u), abs(u) > -1);
	printf("%s %lu %d\n", T(labs(ul)), labs(ul), labs(ul) > -1);
	printf("%s %llu %d\n", T(llabs(ll)), llabs(ll), llabs(ll) > -1);
	printf("%s %lld %d\n", T(imaxabs(ul)), imaxabs(ul), imaxabs(ul) > -1);
	printf("%u %lu %llu %lld\n", abs(i), labs(l), llabs(l), imaxabs(l));
	printf("%u %lu %llu %lld\n", abs(-3), labs(-9), llabs(-3), imaxabs(-9));
	printf("%u %lld\n", gu, gi);
	printf("%s %d %s %ld\n", T(__builtin_abs(u)), __builtin_abs(u), T(__builtin_labs(ul)), __builtin_labs(ul));
	return 0;
}
