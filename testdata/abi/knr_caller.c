#include "knr.h"

long ints();
double floats();
double many();
long manyi();
long mix();
long dflt();
float proto_float(float, char);
long proto_wide(int, double);

int main()
{
	struct pair p;
	float f = 1.25f;
	char c = -3;
	short s = -300;
	long (*pi)() = ints;
	double (*pf)() = floats;

	p.a = 0x100000000L;
	p.b = 77;
	/* in range */
	putl(ints(c, c, 200, s, 60000, -7, 0x200000000L));
	/* out of the range of the parameter: converted on entry */
	putl(ints(0x141, 0x180, 0x1ff, 0x18000, 0x12345, -7, -1L));
	putd(floats(f, 2.5, 0.75f));
	putd(floats(0.1, 0.1, 16777217.0));
	putd(many(f, f, f, f, f, f, f, f, 0.5f, 0.1, 16777217.0));
	putl(manyi(c, c, c, c, c, c, c, c, 0x141, 0x18000, c));
	putl(mix(p, f, "A", c, &p));
	putl(dflt(10, 3));
	putl(pi(c, c, 200, s, 60000, -7, 5L));
	putd(pf(0.1, 0.1, f));
	putd((*pf)(f, f, f));
	putd(proto_float(0.1, 0x141));
	putl(proto_wide(0x141, 0.1));
	return 0;
}
