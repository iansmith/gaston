/* The arguments of a function without a prototype get the default argument
   promotions: the parameters of an old-style definition arrive as int or
   double and are converted to their declared types on entry (C11 6.9.1p10). */
#include <stdio.h>

double half(x) float x; { return x / 2; }
int fsize(x) float x; { return sizeof x; }
float keep(x) float x; { return x; }
int chr(c) char c; { return c; }
int sch(c) signed char c; { return c; }
int uch(c) unsigned char c; { return c; }
int shrt(s) short s; { return s; }
int ushrt(s) unsigned short s; { return s; }
int mixed(c, f, s, d, l) char c; float f; short s; double d; long l;
{
	return c + (int)(f * 2) + s + (int)d + (int)l;
}
double sum8(a, b, c, d, e, f, g, h, i, j) float a, b, c, d, e, f, g, h, i, j;
{
	return a + b + c + d + e + f + g + h + i + j;
}
float *addr(x) float x; { static float keep; float *p = &x; keep = *p; return &keep; }
void change(c, f) char c; float f;
{
	c += 100;
	f *= 3;
	printf("%d %g\n", c, f);
}

/* No prototype in sight of these callers either. */
double late();
int latec();

int main()
{
	double (*ph)() = half;
	int (*pc)() = chr;
	float f = 5;
	char c = 'A';
	short s = -2;

	/* 0.1 is not a float: the conversion on entry shows */
	printf("%.10f %.10f\n", half(0.1), half(f));
	printf("%d\n", fsize(1.0));
	printf("%.10f\n", keep(1.0 / 3));
	/* out of the range of the declared type: converted as if by assignment */
	printf("%d %d %d\n", chr(0x141), sch(0x180), uch(0x1ff));
	printf("%d %d\n", shrt(0x18000), ushrt(-1));
	printf("%d %d %d\n", chr(c), shrt(s), ushrt(s));
	printf("%d\n", mixed(c, f, s, 2.5, 7L));
	printf("%g\n", sum8(f, f, f, f, f, f, f, f, f, 0.5f));
	printf("%g\n", *addr(0.1));
	change(100, 0.5);
	/* through pointers to functions without a prototype */
	printf("%.10f %d\n", ph(0.1), pc(0x141));
	printf("%.10f %d\n", (*ph)(f), (*pc)(c));
	printf("%.10f %d\n", late(f, 0.1f), latec(c, s));
	return 0;
}

double late(a, b) float a, b; { return a + b; }
int latec(a, b) char a; short b; { return a + b; }
