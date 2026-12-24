/* Digit separators, and character constants that stay ones beside numbers. */
#include <stdio.h>

#define S(x) #x
#define ID(x) x
#if 1'000 + 0x1'0 + 0b1'1 + 0'7 != 1026
#error
#endif

int main(void)
{
	double d = 1'000.000'5e-1'0, h = 0x1'2.3'4p1, s = .5'5;
	unsigned long long u = 18'446'744'073'709'551'615ull;

	printf("%d %d %d %d %llu\n", 1'000'000, 0xff'ff, 0b1010'1010, 0'17, u);
	printf("%g %g %g %g\n", d, h, s, ID(1.0'0f));
	printf("%s %d %c%c\n", S(1'0 'a' 2'b), 1+'0', 'x', "a1"[ID(1)]);
	return _Generic(1'0L, long: 0, default: 1);
}
