/* An address in a static initializer is filled in by the linker, 64 bits at
   a time: a bit-field can take one only if it is 64 bits wide. Narrower
   bit-fields take addresses at run time, in automatic objects and in
   assignments, and keep their low bits. The members around the bit-field
   keep their values. */
int printf(const char *, ...);
int g, arr[4];
void f(void) {}
static struct { int a; long x : 64; int y; } w64 = { 1, (long)&arr[2], 5 };
static struct { unsigned long x : 64; long y : 64; int z : 5; } two = { (unsigned long)f, (long)"abc" + 1, -3 };
static struct { int a : 32; int b : 32; long long x : 64; } after = { 7, -8, (long)&g + 2 };
static struct { long x : 64; } ranged[3] = { [0 ... 2] = { (long)&g } };
static union { long x : 64; int i; } un = { (long)&g };
static struct { struct { long x : 64; } in; char c; } nested = { { (long)arr }, 'c' };
struct narrow { int a : 3; long x : 40; int y; };
static struct narrow zero = { 1, 0, 5 }, number = { 2, 0xffffffffffL, 6 };
static struct { _Bool set : 1; int k : 4; } truth = { &g, 5 };  /* an address is not null */

int main(void)
{
	printf("w64: %d %d %d\n", w64.a, w64.x == (long)&arr[2], w64.y);
	printf("two: %d %d %d\n", two.x == (unsigned long)f, *(char *)two.y, two.z);
	printf("after: %d %d %d\n", after.a, after.b, after.x == (long)&g + 2);
	printf("ranged: %d %d %d\n", ranged[0].x == (long)&g, ranged[1].x == (long)&g, ranged[2].x == (long)&g);
	printf("union: %d, nested: %d %c\n", un.x == (long)&g, nested.in.x == (long)arr, nested.c);
	printf("narrow: %d %ld %d, %d %ld %d\n", zero.a, (long)zero.x, zero.y, number.a, (long)number.x, number.y);
	printf("truth: %d %d\n", truth.set, truth.k);

	struct narrow a = { 1, (long)&g, 5 };
	printf("automatic: %d %d %d\n", a.a, a.x == ((long)&g << 24 >> 24), a.y);
	a.x = (long)arr;
	printf("assigned: %d %d %d\n", a.a, a.x == ((long)arr << 24 >> 24), a.y);
	static struct { long x : 64; int k; } loc = { (long)&&lab, 9 };
lab:
	printf("label: %d %d\n", loc.x == (long)&&lab, loc.k);
	return 0;
}
