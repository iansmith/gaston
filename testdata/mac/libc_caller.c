/* The C library of macOS is called with the arguments where macOS has them:
 * printf, whose unnamed arguments are on the stack, and vprintf, which takes
 * the va_list of the compiler. Run on a Mac only. */
int printf(const char *fmt, ...);
int sscanf(const char *s, const char *fmt, ...);
int say(const char *fmt, ...);
int say2(char *buf, unsigned long size, const char *fmt, ...);

int main(void)
{
	char buf[200];
	long a;
	double d;
	int n;
	n = printf("%s %d %s %g %s %ld %s %c %s %d %s %.2f\n",
	           "one", 2, "three", 4.5, "five", 6L, "seven", '8', "nine", 10, "eleven", 12.25);
	printf("%d\n", n);
	n = say("%d %s %.1f %d %s %.1f %d %s %.1f %d %s %.1f %s\n",
	        1, "a", 1.5, 2, "b", 2.5, 3, "c", 3.5, 4, "d", 4.5, "end");
	printf("%d\n", n);
	printf("%.1f %.1f %.1f %.1f %.1f %.1f %.1f %.1f %.1f %.1f %s\n",
	       1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0, 8.0, 9.0, 10.0, "tail");
	n = say2(buf, 200, "%s-%d-%.3f-%s-%x-%lu-%s-%s-%d", "p", 1, 2.125, "q", 255, 5000000000UL, "r", "s", -9);
	printf("%d %s\n", n, buf);
	n = sscanf("42 7.5 rest", "%ld %lf %s", &a, &d, buf);
	printf("%d %ld %g %s\n", n, a, d, buf);
	/* fifteen arguments of mixed types, after the format */
	n = printf("%d %s %c %ld %.2f %u %lld %s %.3f %x %hd %lu %g %p %d\n",
	           -1, "two", '3', 4000000000L, 5.25, 6u, -7000000000LL, "eight", 9.125f, 0xabc,
	           (short)-11, 12UL, 1.3e10, (void *)0, 15);
	printf("%d\n", n);
	return 0;
}
