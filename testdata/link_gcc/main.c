/* Every way in which gcc refers to a symbol of a static program. */
extern int printf(const char *, ...);
extern int shared, common_like;
extern const int limits[4];
extern __thread int thread_init;
extern __thread long thread_zero;
extern long far_array[5000];
extern struct quad { long a, b; } quad;
int twice(int);
extern int nowhere(void) __attribute__((weak));
extern int no_object __attribute__((weak));

static __thread char thread_local_buf[6000];
static __thread short thread_after = 9;
static char bytes[3];
static short halves[3];
static struct quad copy __attribute__((aligned(16)));
static const char *const names[] = { "zero", "one", "two" };
static int (*const table[])(int) = { twice, 0 };
static const int *const inside = &limits[2];

__attribute__((noinline)) static int chosen(int x)
{
	switch (x) {
	case 0: return 3;
	case 1: return twice(x);
	case 2: return shared;
	case 3: return limits[x];
	case 4: return common_like;
	case 5: return 77;
	}
	return -1;
}

__attribute__((noinline)) static int tail(int x) { return twice(x + 1); }
__attribute__((noinline)) static void copies(void) { copy = quad; }

int main(void)
{
	shared += 1;
	common_like = 4;
	bytes[1] = 'b';
	halves[2] = -2;
	far_array[4999] = 12345678901;
	copies();
	thread_zero = 5;
	thread_init++;
	thread_local_buf[5999] = 'z';
	for (int i = -1; i < 6; i++)
		printf("%d ", chosen(i));
	printf("\n%c %d %ld %ld %ld\n", bytes[1], halves[2], far_array[4999], copy.a, copy.b);
	printf("%ld %d %c %d\n", thread_zero, thread_init, thread_local_buf[5999], thread_after);
	printf("%s %d %d %d\n", names[2], table[0](21), *inside, tail(1));
	printf("%d %d\n", nowhere ? nowhere() : -1, &no_object ? no_object : -2);
	return 0;
}
