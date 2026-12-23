extern int printf(const char *, ...);
extern double lgamma(double);
extern int signgam;

int main(void)
{
	double v = lgamma(-0.5);
	printf("%.4f %d\n", v, signgam);
	v = lgamma(3.5);
	printf("%.4f %d\n", v, signgam);
	return 0;
}
