/* The attribute section on a static object of a block: it is in that section
   with the other objects there, initialized or not, whatever its type. */
int printf(const char *, ...);
extern int __start_mine[], __stop_mine[];
extern char __start_text[], __stop_text[];
int shared __attribute__((section("mine"))) = 100;

static int count(void)
{
	static int n __attribute__((section("mine"))) = 5;
	static int m __attribute__((__section__("mine")));
	static const int k __attribute__((section("ro"))) = 9;
	return n++ + m++ + k;
}

static inline int twice(void)
{
	static int n __attribute__((section("mine"))) = 1000; /* another object */
	{
		static __attribute__((section("mine"))) int n = 20000, o = 300000;
		n++;
		o++;
	}
	return ++n;
}

int main(void)
{
	static __attribute__((section("mine"), aligned(8))) int z = 3;
	static struct { char c[3]; } s __attribute__((section("text"))) = { "ab" };
	static char a[] __attribute__((section("text"))) = "cde", *p __attribute__((section("pointers"))) = a;
	int c = count(), d = count(), sum = 0;
	twice();
	for (int *q = __start_mine; q < __stop_mine; q++)
		sum += *q;
	printf("%d %d %d %d %d\n", c, d, sum, z, shared);
	printf("%d %d %s %s\n", s.c >= __start_text && s.c < __stop_text,
	       a >= __start_text && a < __stop_text, s.c, p);
	return 0;
}
