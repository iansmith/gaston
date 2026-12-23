/* Weak, alias and const thread-locals, every scalar width, and a thread-local
 * array larger than a page next to ordinary zero-initialized data. */
int printf(const char *, ...);

extern __thread long w __attribute__((weak));
__thread long base = 5;
extern __thread long al __attribute__((alias("base")));
extern __thread long wal __attribute__((weak, alias("base")));
__thread const long k = 9;
static __thread const char msg[6] = "hello";
__thread struct { char c; long l[3]; } s = { 'x', { 1, 2, 3 } };
__thread long big[100000];
long plain[100000];
__thread long after = 4;
__thread unsigned char uc = 250, uc2 = 1;
__thread short sh = -300, sh2 = 2;
__thread int i = -70000, i2 = 3;
__thread unsigned u = 4000000000u;
__thread float f = 1.5f;
__thread char last = 'z'; /* .tdata of this file ends unaligned */

extern __thread long other;
extern __thread char wide[];
long *get(void);
long *member(void);

int main(void)
{
	long *p = &s.l[1], n, sum = 0;

	al++;
	wal++;
	*p += 40;
	after++;
	printf("%ld %ld %s %c %ld %ld %d\n", base, k, msg, s.c, s.l[1], after, get() == &other);
	other += 2;
	printf("%ld %ld %ld\n", *get(), w, *member());

	uc += 10;
	sh -= 5;
	i *= 2;
	u += 1000000000u;
	f *= 3;
	printf("%d %d %d %d %d %d %u %d %c\n", uc, uc2, sh, sh2, i, i2, u, (int)f, last);

	for (n = 0; n < 100000; n++) big[n] = n;
	for (n = 0; n < 100000; n++) sum += plain[n];
	printf("%ld %ld\n", sum, big[99999]);
	printf("%d %d\n", (int)((unsigned long)&other % 8), (int)((unsigned long)wide % 64));
	return 0;
}
