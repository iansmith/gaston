/* Alignment of thread-local objects, in the main thread and in another. */
int printf(const char *fmt, ...);
int pthread_create(unsigned long *t, void *attr, void *(*fn)(void *), void *arg);
int pthread_join(unsigned long t, void **ret);

__thread char c0 = 1;
__thread long a16 __attribute__((aligned(16))) = 16;
__thread char c1 = 2;
_Alignas(32) __thread char a32 = 32;
__thread char c2;
_Alignas(64) _Thread_local long z64;
__thread char c3;
static __thread __attribute__((aligned(32))) char z32[3];
__thread long twice __attribute__((aligned(64))); /* the alignment is that of all declarations */
__thread long twice = 2;

static void *check(void *who)
{
	static __thread char c4 = 3;
	_Alignas(64) static __thread long s64 = 64;
	printf("%s: %ld %ld %ld %ld %ld %ld\n", (char *)who, (long)&twice % 64, (long)&a16 % 16, (long)&a32 % 32,
	       (long)&z64 % 64, (long)z32 % 32, (long)&s64 % 64);
	printf("%s: %d %ld %d %d %d %ld %d %d %d %ld\n", (char *)who, c0, a16, c1, a32, c2, z64, c3,
	       z32[2], c4, s64);
	c0++; a16++; c1++; a32++; c2++; z64++; c3++; z32[2]++; c4++; s64++;
	return 0;
}

int main(void)
{
	unsigned long t;
	check("main");
	check("main");
	if (pthread_create(&t, 0, check, "thread")) return 1;
	pthread_join(t, 0);
	return 0;
}
