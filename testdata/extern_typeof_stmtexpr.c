/* "extern" in a block whose typeof has a statement expression (GNU C): the
   type is that of its last expression, with what the statement expression
   declares for itself, and nothing in it is evaluated. */
int printf(const char *, ...);
long xl = 100;
char xc = 7;
unsigned short xu = 65535;
long *xp = &xl;
double xd = 2.5;
int touched;
static int f(int par) {
	int loc = 3;
	extern __typeof__(({ long tmp = par; touched++; tmp; })) xl;
	extern __typeof__(({ (char)loc; })) xc;
	extern __typeof__(({ unsigned short tmp = 1; tmp; })) xu, *xup;
	extern __typeof__(({ long tmp; &tmp; })) xp;
	extern __typeof__(({ int loc = 1; loc + 0.5; })) xd;
	xup = &xu;
	printf("%d %d %d %d %d\n", (int)sizeof xl, (int)sizeof xc, (int)sizeof xu, (int)sizeof *xp, (int)sizeof xd);
	return xl + xc + *xup + *xp + (int)(xd * 2) + loc + par;
}
unsigned short *xup;
int main(void) {
	printf("%d %d\n", f(1), touched);
	return 0;
}
