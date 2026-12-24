/* A program's own functions with the names of the absolute value functions:
   which of them a call by name reaches depends on how they are declared and
   on the options (see absbuiltin.go). The program prints which calls were
   operations ("3") and which reached the function ("300"). */
int printf(const char *, ...);

long long llabs(long long);
long labs(long);
int abs(int);
double fabs(double);
float fabsf(float);
long double fabsl(long double);
long imaxabs(long);

static int knr(void);
static int block(void);
static int builtin_names(void);

int main(void)
{
	long long a = -1;
	long b = -2;
	int c = -3;
	double d = -4;
	float e = -5;
	long double f = -6;
	long g = -7;
	printf("by name: %lld %ld %d %g %g %g %ld\n", llabs(a), labs(b), abs(c), fabs(d), (double)fabsf(e), (double)fabsl(f), imaxabs(g));
	printf("in parentheses: %d %g\n", (abs)(c), (fabs)(d));
	printf("old declaration: %d\n", knr());
	printf("declared in a block: %d\n", block());
	printf("__builtin_: %d\n", builtin_names());
	return 0;
}

long long llabs(long long x) { return 100; }
long labs(long x) { return 200; }
int abs(int x) { return 300; }
double fabs(double x) { return 400; }
float fabsf(float x) { return 500; }
long double fabsl(long double x) { return 600; }
long imaxabs(long x) { return 700; }

static int builtin_names(void)
{
	int c = -3;
	double d = -4;
	return __builtin_abs(c) + (int)__builtin_fabs(d) + (int)__builtin_labs(c) + (int)__builtin_llabs(c) +
		(int)__builtin_imaxabs(c) + (int)__builtin_fabsf(c) + (int)__builtin_fabsl(c);
}

static int knr_inner();

static int knr(void)
{
	return knr_inner();
}

static int block(void)
{
	int c = -3;
	{
		extern int abs(int);
		extern double fabs(double);
		return abs(c) + (int)fabs(-2.0);
	}
}

/* A declaration without a prototype is still the library's function. */
int abs();

static int knr_inner()
{
	int c = -3;
	return abs(c);
}
