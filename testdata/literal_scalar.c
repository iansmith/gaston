/* Compound literals of scalar types: as the initializers of static objects,
   where GNU C takes them for constants, and evaluated. */
#include <stdio.h>
static int g = 7;
int a = (int){3};
int b = 1 ? (int){300} : 2;
int c = {(long){0x100000003}};
int *d = (int *){&g};
int d2[] = {(char){300}, (double){2.9}, [4 ... 5] = (long){9}};
double e[] = {(int){3}, (float){1.5f}, (unsigned long){18446744073709551615u}};
struct { int a : 3; _Bool b; const char *s; signed char c; } f = {(long){10}, (int){256}, (char *){"text"}, (int){200}};
int h = (int){(char){(int){0x141}}};
int *i = &(int){(long){0x200000005}};
unsigned long j = (unsigned long){-1};

static int evaluated(int n)
{
	static int s = (int){5};
	static short t[] = {(int){70000}, (short){-1}};
	int v[(int){3}], w = (int){n} + 1;
	int *p = &(int){n};
	for (int k = 0; k < (int){3}; k++)
		v[k] = (int){k} * (long){n};
	(*p)++;
	s += *p;
	return s * 1000 + t[0] + t[1] + v[2] + w + (int)sizeof v + ((int){0} ? 100 : 1) + ((int){1} && (int){n});
}

int main(void)
{
	printf("%d %d %d %d\n", a, b, c, *d);
	printf("%d %d %d %d %d %zu\n", d2[0], d2[1], d2[2], d2[4], d2[5], sizeof d2);
	printf("%g %g %g\n", e[0], e[1], e[2]);
	printf("%d %d %s %d\n", f.a, f.b, f.s, f.c);
	printf("%d %d %lx\n", h, *i, j);
	printf("%d %d\n", evaluated(4), evaluated(5));
	return 0;
}
