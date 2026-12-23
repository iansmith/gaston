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
	return 0;
}
