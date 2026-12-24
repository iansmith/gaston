/* "extern" in a block with a type that typeof takes from what the function
   declares: a local, a static local, a parameter, a member, an array, an
   expression, a typedef made in the block. The object is the one at file
   scope. */
int printf(const char *, ...);
struct pair { short a; long b; };
long xl = 100;
short xs = 7;
char xc[3] = {1, 2, 3};
long *xp = &xl;
unsigned char xu = 250;
long xm = 9;
double xd = 2.5;
static int sizes(int par) {
	long loc = 1;
	static short sloc;
	char arr[3];
	struct pair pr = {1, 2};
	extern __typeof__(loc) xl;
	extern __typeof__(sloc) xs;
	extern __typeof__(arr) xc;
	extern __typeof__(&loc) xp;
	extern __typeof__(pr.b) xm;
	typedef __typeof__(loc + 0.5) T;
	extern T xd;
	{
		unsigned char loc = 3;
		extern __typeof__(loc) xu;
		par += xu + (int)sizeof xu;
	}
	xl += loc;
	*xp += 1;
	return par + (int)sizeof xl * 1000 + (int)sizeof xs * 100 + (int)sizeof xc * 10 + (int)sizeof xm + (int)(xd * 2);
}
int main(void) {
	printf("%d\n", sizes(0));
	printf("%ld %d %d %ld %d\n", xl, xs, xc[2], *xp, xu);
	return 0;
}
