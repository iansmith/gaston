// A string literal with more characters than the array it initializes: gcc
// warns and takes the characters that fit. The terminating zero alone may be
// left out without a word (C11 6.7.9p14).
#include <stdio.h>

struct t { char n[2]; int k; };

char gc[2] = "abc";
char gd[3] = "abcdef";
char gh[2] = {"xyz"};
char fits[3] = "abc";
const char gk[1] = "kl";
unsigned char gu[2] = "uvw";
signed char gs[2] = "stu";
struct t gt = {"xyz", 5};
struct t ga[2] = {{"abc", 1}, "def", 2};
unsigned short gw[2] = u"abc";
unsigned int gq[1] = U"ab";
char gg[2][2] = {"abc", "de", "f"};
char ge[0] = "a";
char empty[0] = "";
int after = 9;

int main(void) {
	char c[2] = "abc";
	char d[4] = "abcdefg";
	int guard = 5;
	struct t t = {"pqr", 7};
	static char sc[3] = "wxyz";
	printf("%c%c %.4s %d %c%c %d %.3s\n", c[0], c[1], d, guard, t.n[0], t.n[1], t.k, sc);
	printf("gc %c%c gd %.3s gh %c%c fits %.3s gk %c gu %c%c gs %c%c\n", gc[0], gc[1], gd, gh[0], gh[1], fits, gk[0],
		gu[0], gu[1], gs[0], gs[1]);
	printf("gt %c%c %d ga %c%c %d %c%c %d\n", gt.n[0], gt.n[1], gt.k, ga[0].n[0], ga[0].n[1], ga[0].k, ga[1].n[0], ga[1].n[1], ga[1].k);
	printf("gw %d %d gq %d gg %c%c%c%c after %d\n", gw[0], gw[1], gq[0], gg[0][0], gg[0][1], gg[1][0], gg[1][1], after);
	printf("sizes %zu %zu %zu %zu %zu %zu %zu %zu\n", sizeof gc, sizeof gw, sizeof gq, sizeof gg, sizeof ge, sizeof empty,
		sizeof c, sizeof (char[2]){"abc"});
	return 0;
}
