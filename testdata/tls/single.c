/* Thread-locals in a program with one thread. */
int printf(const char *fmt, ...);
char before = 1;
__thread char c = 3;
__thread long a = 5;
_Alignas(64) __thread long z;
__thread long arr[3] = { 1, 2, 3 };
__thread char room[200];
static __thread char *s = "text";
long after = 6;

static long next(void) { static __thread long n; return ++n; }

int main(void)
{
	long *p = &a, i, sum = 0;
	a++; z += 9; arr[1] = 20; room[199] = 'r';
	for (i = 0; i < 3; i++) sum += arr[i];
	for (i = 0; i < 199; i++) sum += room[i];
	printf("%d %ld %ld %ld %c %s\n", c, *p, z, sum, room[199], s);
	printf("%ld %ld %ld %d %ld\n", next(), next(), (long)&z % 64, before, after);
	return 0;
}
