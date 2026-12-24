/* A static function, and one with another type, are the program's whatever
   the options are. */
int printf(const char *, ...);

static int abs(int x) { return 300; }
static double fabs(double x) { return 400; }
long labs(long x, long y);

int main(void)
{
	int c = -3;
	double d = -4;
	long l = -5;
	printf("%d %g %ld\n", abs(c), fabs(d), labs(l, l));
	return 0;
}

long labs(long x, long y) { return 500; }
