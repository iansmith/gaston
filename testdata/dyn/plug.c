/* A library that a program loads while its threads run (load.c). */
#ifndef N
#define N 1
#endif
#define CAT_(a, b) a##b
#define CAT(a, b) CAT_(a, b)
int printf(const char *, ...);
int *__errno_location(void);
int abs(int);

__thread int CAT(value, N) = 100 * N;
__thread char CAT(zeros, N)[3000];
static __thread struct { _Alignas(64) int n; } aligned = { 7 };
static __thread int *self = 0;
int CAT(shared, N);

int CAT(bump, N)(int by)
{
	if (!self)
		self = &aligned.n;
	aligned.n += by;
	CAT(zeros, N)[2999] += by;
	CAT(value, N) += by;
	/* The address stays the thread's, and so does the alignment. */
	if (self != &aligned.n || (unsigned long)self % 64)
		return -1;
	return CAT(value, N) + aligned.n - 7 + CAT(zeros, N)[2999];
}

/* errno is the thread's too, and that of the C library. */
void CAT(fail, N)(int e) { *__errno_location() = e; }

/* The program covers the C library's abs, for this library too. */
int CAT(covered, N)(int x) { return abs(x); }

__attribute__((constructor)) static void up(void) { printf("plug %d up\n", N); }
__attribute__((destructor)) static void down(void) { printf("plug %d down\n", N); }
