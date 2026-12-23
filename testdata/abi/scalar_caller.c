#include "scalar.h"
void putl(long v);
void putd(double d);

int weigh(int a, int b, int c, int d, int e, int f, int g, int h, int i, int j)
{
	return a + 2 * b + 3 * c + 4 * d + 5 * e + 6 * f + 7 * g + 8 * h + 9 * i + 10 * j;
}

int nested(int x)
{
	/* An argument that is itself a call with stack arguments. */
	return weigh(1, 2, 3, 4, 5, 6, 7, 8, weigh(1, 1, 1, 1, 1, 1, 1, 1, 1, x),
	             weigh(0, 0, 0, 0, 0, 0, 0, 0, x, 1));
}

int main(void)
{
	char buf[4];
	putl(ints10(1, -2, 3, -4, 5, -6, 7, -8, 9, -10));
	buf[0] = 1; buf[1] = 77; buf[2] = 3;
	putl(widths(-1, 255, -300, 65535, -70000, 4000000000u, -5000000000, 6000000000,
	            -128, 200, -32768, 40000, -2147483647, 4294967295u, 1234567890123, buf));
	putd(doubles10(1.5, 2.5, 3.5, 4.5, 5.5, 6.5, 7.5, 8.5, 9.5, 10.5));
	putd(floats10(1.5f, 2.5f, 3.5f, 4.5f, 5.5f, 6.5f, 7.5f, 8.5f, 9.5f, 10.5f));
	putd(mixed(1, 2.25, 3, 4.25f, 5, 6, 7, 8, 9, 10, 11.25f, 12.25, 13.25, 14.25,
	           15.25, 16.25, 17.25f, 18, 19.25, 200));
	putl(fcmp(1.5f, 2.5, 3.5f));
	putd(halff(5.0f));
	putd(halfd(5.0));
	putl((long)ulong_max());
	putl(second(buf, buf + 2)[0]);
	putl(apply(weigh, 10));
	putl(nested(3));
	return 0;
}
