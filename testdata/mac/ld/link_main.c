/* A program for the tests of the linker that writes a program for macOS
   (macldout_test.go). It has one of each thing that a linker has to get
   right, and prints what it finds, so that the same lines come out whoever
   links it: the linker of a Mac, or gaston's. It includes no header: clang
   compiles it on Linux too, where there are none of macOS.

   gaston does not compile it yet: thread-local variables and constructors
   for macOS are GAST-150 and GAST-151. The linker takes them from clang's
   object files all the same. */
int printf(const char *, ...);
int puts(const char *);
int fputs(const char *, void *);
unsigned long strlen(const char *);
void *malloc(unsigned long);
void free(void *);
int pthread_create(void **, const void *, void *(*)(void *), void *);
int pthread_join(void *, void **);
int atexit(void (*)(void));
extern char **environ;
extern void *__stdoutp;
/* A library may lack it when the program runs; libSystem has it. */
unsigned long strlcat(char *, const char *, unsigned long) __attribute__((weak_import));

/* Of link_other.c, link_asm.s and the archive. */
int other_add(int, int);
int other_weak(void);
int from_archive(int);
long asm_distance(void);
long asm_through_got(void);
extern int other_counter;
extern int *other_pointer;
extern __thread int other_tls;
extern const char *const other_names[];
extern int tentative_both;

int tentative_both; /* a tentative definition here and in link_other.c: one variable */
int tentative_here; /* and one that only this file has */

static int local_same(void) { return 1; } /* link_other.c has a function of this name too */

/* Words of data that hold an address: of the program, which moves with it,
   and of a library, which is known when the program starts. */
static int counter = 5;
static int *const pointer_to_counter = &counter;
static int (*const printer)(const char *, ...) = printf;
static char ***const environ_at = &environ;
static const char *const tail = "0123456789" + 4;
static long big[4000];
static long *const far = &big[3000];
static void *const *const stdout_at = &__stdoutp;
static int (*table[])(int, int) = { other_add, 0, other_add };

/* Thread-local variables: one that begins with a value, one that begins as
   zero, and one of another file. */
__thread int tls_value = 7;
__thread long tls_zero;

static int constructed;
__attribute__((constructor)) static void construct(void) { constructed = 41 + local_same(); }

static void at_exit(void) { puts("at exit"); }

static void *thread(void *arg)
{
	long n = (long)arg;
	tls_value += n;
	tls_zero = tls_value * 2;
	other_tls += n;
	return (void *)(long)(tls_value + tls_zero + other_tls);
}

int main(int argc, char **argv)
{
	void *threads[4], *result;
	char buf[16] = "ab";
	char *heap = malloc(32);
	long sum = 0;
	int i;

	atexit(at_exit);
	printf("constructed %d\n", constructed);
	printf("counter %d %d\n", *pointer_to_counter, other_counter + *other_pointer);
	printer("add %d %d %d\n", other_add(1, 2), table[2](3, 4), table[1] == 0);
	printf("names %s %s %s %s\n", other_names[0], other_names[1], other_names[2], tail);
	far[0] = 11;
	printf("far %ld %d\n", big[3000], far == big + 3000);
	printf("environ %d %d\n", *environ_at == environ, environ != 0);
	fputs("through stdout\n", *stdout_at);
	printf("weak %d %d\n", other_weak(), strlcat != 0);
	if (strlcat)
		strlcat(buf, "cd", sizeof buf);
	printf("strlcat %s %lu\n", buf, strlen(buf));
	tentative_both = 3;
	tentative_here = 4;
	printf("tentative %d\n", other_add(0, 0) + tentative_here);
	printf("archive %d\n", from_archive(5));
	printf("asm %ld %ld\n", asm_distance(), asm_through_got());
	for (i = 0; i < 4; i++)
		pthread_create(&threads[i], 0, thread, (void *)(long)(i + 1));
	for (i = 0; i < 4; i++) {
		pthread_join(threads[i], &result);
		sum = sum * 1000 + (long)result;
	}
	printf("threads %ld main %d %ld %d\n", sum, tls_value, tls_zero, other_tls);
	heap[0] = 'x';
	heap[1] = 0;
	printf("heap %s args %d\n", heap, argc);
	free(heap);
	return 0;
}
