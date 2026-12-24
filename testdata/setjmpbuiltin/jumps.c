/* __builtin_setjmp gives 0 and, when __builtin_longjmp comes back to it, 1.
 * The frame and the stack pointer are then those of the call. undef() has no
 * definition: what follows __builtin_longjmp is not reached, and both
 * compilers link this file. The output is compared with that of gcc's
 * program. */
#include <stdio.h>
#include <string.h>

void undef(void);

static void *buf[5], *other[5];
static unsigned long words[5];

__attribute__((noinline)) static void leap(void *b)
{
	__builtin_longjmp(b, 1);
	undef();
}

/* Some frames between the two calls. */
__attribute__((noinline)) static int deep(int n, void *b)
{
	char pad[40];
	memset(pad, n, sizeof pad);
	if (n == 0)
		leap(b);
	return deep(n - 1, b) + pad[0];
}

static int twice(void)
{
	volatile int n = 0;
	int r = __builtin_setjmp(buf);
	printf("twice: %d %d\n", r, n);
	if (r == 0) {
		n = 5;
		deep(10, buf);
	}
	return r + n;
}

/* What alloca gave before the call stays; what it gave after it is released,
 * so the next block is at the same place. */
static int stack(int n)
{
	char *volatile before = __builtin_alloca(n);
	char *volatile after;
	volatile int rounds = 0;
	strcpy(before, "kept");
	if (__builtin_setjmp(buf)) {
		char *again = __builtin_alloca(n);
		printf("stack: %s %d %d\n", before, rounds, again == after);
		return 1;
	}
	after = __builtin_alloca(n);
	memset(after, 'x', n);
	rounds++;
	deep(3, buf);
	return 0;
}

/* A frame with a variable length array and an object of a larger alignment. */
static long vla(int n)
{
	volatile int a[n];
	_Alignas(64) volatile long wide = 7;
	a[n - 1] = 1;
	if (!__builtin_setjmp(buf)) {
		a[n - 1] = 3;
		wide = 9;
		deep(2, buf);
	}
	return a[n - 1] + wide + ((unsigned long)&wide % 64 == 0);
}

/* Two buffers, calls in a loop, a buffer of another type and a pointer to
 * the array. */
static int loop(void)
{
	volatile int i, sum = 0;
	for (i = 0; i < 4; i++) {
		if (__builtin_setjmp(i & 1 ? other : buf) == 0)
			leap(i & 1 ? other : buf);
		else
			sum += 10 + i;
	}
	if (!__builtin_setjmp(words))
		leap(words);
	else
		sum += 100;
	if (!__builtin_setjmp(&words))
		deep(1, &words);
	else
		sum += 1000;
	return sum;
}

/* Arguments on the stack. */
__attribute__((noinline)) static long many(long a, long b, long c, long d, long e, long f, long g, long h, long i, long j, double x)
{
	volatile long s = a + j;
	if (__builtin_setjmp(buf))
		return s + c + d + e + f + g + h + i + j + (long)x;
	s += b;
	deep(1, buf);
	return -1;
}

/* The result as an operand, and as the condition of a loop. */
static int operand(void)
{
	volatile int k = 0, turns = 0;
	switch (__builtin_setjmp(buf) + 10) {
	case 10:
		k++;
		leap(buf);
	case 11:
		k += 20;
	}
	while (__builtin_setjmp(other) < 1) {
		turns++;
		leap(other);
	}
	return k * 10 + turns;
}

/* A buffer in the frame of the caller, and the jump out of a callback. */
static void *volatile handed;
static int compare(const void *a, const void *b)
{
	if (*(const int *)a == 3 || *(const int *)b == 3)
		leap(handed);
	return *(const int *)a - *(const int *)b;
}

static void sort(int *v, int n)
{
	for (int i = 1; i < n; i++)
		for (int j = i; j > 0 && compare(&v[j - 1], &v[j]) > 0; j--) {
			int t = v[j];
			v[j] = v[j - 1];
			v[j - 1] = t;
		}
}

static int callback(void)
{
	void *local[5];
	int v[] = { 5, 4, 9, 3, 1 };
	volatile int state = 1;
	handed = local;
	if (__builtin_setjmp(local))
		return state + 40;
	state = 2;
	sort(v, 5);
	return -1;
}

int main(void)
{
	printf("%d\n", twice());
	printf("%d\n", stack(24));
	printf("%ld\n", vla(6));
	printf("%d\n", loop());
	printf("%ld\n", many(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11.5));
	printf("%d\n", operand());
	printf("%d\n", callback());
	return 0;
}
