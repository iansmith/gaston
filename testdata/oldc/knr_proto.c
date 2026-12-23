/* An old-style definition after a prototype: GCC compiles the definition as
   the prototype says, so a float parameter stays a float, and the calls are
   checked against the prototype. */
#include <stdio.h>

float fl(float);
int ch(char);
int wide(int);
double dbl(double);
int two(int, long);
unsigned us(unsigned short, char *);
int nothing(void);
int ptr(const char *, int *);

float fl(x) float x; { return x / 3; }
/* The prototype has the promoted type: the parameter is converted. */
int wide(c) char c; { return c; }
double dbl(x) float x; { return x; }
int ch(c) char c; { return c + 1; }
int two(a, b) int a; long b; { return a + (int)(b >> 32); }
unsigned us(s, p) unsigned short s; char *p; { return s + p[0]; }
int nothing() { return 7; }
int ptr(s, a) const char *s; int a[]; { return s[0] + a[0]; }

int main(void)
{
	float (*pf)(float) = fl;
	int (*pw)(int) = wide;
	int one = 1;
	printf("%.10f %.10f\n", fl(1), pf(2));
	printf("%d %d\n", wide(0x141), pw(0x180));
	printf("%.10f\n", dbl(0.1));
	printf("%d\n", ch('A'));
	printf("%d\n", two(1, 0x500000000L));
	printf("%u\n", us(65535, "A"));
	printf("%d\n", nothing());
	printf("%d\n", ptr("A", &one));
	return 0;
}
