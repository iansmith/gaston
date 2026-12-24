// A library function called by its __builtin_ name has gcc's prototype for
// it, whatever the program declares under the name of the function: that is
// another function, with its own types, and they do not reach the call.
int printf(const char *, ...);

double sqrt(int);                        // the argument is a double
int floor(double);                       // the result is a double
float ceil(float);
double ldexp(double, long);              // the second argument is an int
float atan2(float, float);
int strlen(int);                         // the argument is a pointer, the result an unsigned long
char *memcpy(char *, const char *, int); // pointers to anything
void *memset(char *, long, char);
int strcmp(long, long);
double strncmp(const char *);            // three arguments, the result an int
int strchr(void);                        // two arguments, the result a pointer
void *calloc(int);                       // two arguments
void free(int);
unsigned char toupper(char *);

int main(void)
{
	volatile int n = 16;
	volatile float f = 2.75f;
	int a[4] = {1, 2, 3, 4}, b[4];
	const int *ca = a;
	char buf[16], *end;
	const char *num = "  42abc";

	printf("%g %g %g\n", __builtin_sqrt(n), __builtin_floor(f), __builtin_ceil(f));
	printf("%g %.4f\n", __builtin_ldexp(n, 3), __builtin_atan2(n, n));
	printf("%d %d %d\n", (int)sizeof(__builtin_sqrt(n)), (int)sizeof(__builtin_floor(f)), (int)sizeof(__builtin_ceil(f)));
	printf("%lu %d\n", __builtin_strlen(num), (int)sizeof(__builtin_strlen(num)));

	__builtin_memcpy(b, ca, sizeof a);
	printf("%d %d %d %d\n", b[0], b[1], b[2], b[3]);
	__builtin_memset(b, 0, sizeof b - sizeof b[0]);
	printf("%d %d %d %d\n", b[0], b[1], b[2], b[3]);
	printf("%d %d\n", __builtin_strcmp(num, "  42abc"), __builtin_strcmp(num, "zz") < 0);

	printf("%d %d %d\n", __builtin_strncmp(num, "  43", 3), __builtin_strncmp(num, "  43", n) < 0, (int)sizeof(__builtin_strncmp(num, num, 1)));
	end = __builtin_strchr(num, 'a');
	printf("%s %d\n", end, (int)sizeof(__builtin_strchr(num, 'a')));

	int *p = __builtin_calloc(n, sizeof *p);
	p[15] = 7;
	printf("%d %d\n", p[0] + p[14], p[15]);
	__builtin_free(p);

	buf[0] = __builtin_toupper('q');
	buf[1] = 0;
	printf("%s %d\n", buf, (int)sizeof(__builtin_toupper('q')));
	return 0;
}
