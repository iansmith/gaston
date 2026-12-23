/* "int f();" says nothing about the parameters: a call takes any arguments,
   which get the default argument promotions (C11 6.5.2.2p6). */
#include <stdio.h>

int count();
double avg();
long big();
char *pick();
void show();
int (*table[2])();

int main(void)
{
	float f = 1.5f;
	char c = 3;
	short s = 4;
	printf("%d\n", count(c, s, 5));
	printf("%g\n", avg(f, 2.5, f));
	printf("%ld\n", big(1, 2L, c));
	printf("%s\n", pick("abc", "def", 1));
	show(f, c);
	table[0] = count;
	table[1] = (int (*)())big;
	printf("%d %d\n", table[0](1, 2, 3), (*table[0])(c, c, c));
	return 0;
}

int count(int a, int b, int c) { return a + b + c; }
double avg(double a, double b, double c) { return (a + b + c) / 3; }
long big(int a, long b, int c) { return a + (b << 40) + c; }
char *pick(char *a, char *b, int which) { return which ? b : a; }
void show(double d, int i) { printf("%g %d\n", d, i); }
