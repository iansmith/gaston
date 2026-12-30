/* Thread-local variables on macOS (GAST-150): four threads and the first one
   each write their own copies, and the program prints what each found. The
   variables are of this file and of tls_other.c, which another compiler may
   compile: both must mean the same variable by a name. It includes no
   header, so that clang compiles it on Linux too. */
int printf(const char *, ...);
int pthread_create(void **, const void *, void *(*)(void *), void *);
int pthread_join(void *, void **);
int sched_yield(void);

__thread int counter = 100;       /* begins with a value; tls_other.c adds to it */
__thread long zeroed;             /* begins as zero */
static __thread char name[8] = "t?";
__thread struct pair { long a; double b; } pair = { 3, 1.5 };
extern __thread int other_count;  /* of tls_other.c */
extern __thread long other_array[4];
extern __thread double other_real;

int other_bump(int by);           /* adds to counter and to other_count */
long other_sum(void);             /* of other_array */
int *other_address(void);         /* &counter, as tls_other.c takes it */
long other_main_zeroed(void);     /* zeroed, as tls_other.c reads it */

/* A variable of one function, which every thread has too. */
static int calls(void)
{
	static __thread int n;
	return ++n;
}

/* The value of a thread-local variable where another argument is already in
   its register, and where arguments are on the stack. */
static long mix(long a, long b, long c, double d) { return a * 1000000 + b * 1000 + c + (long)d; }
static void spread(long a, long b, long c, long d, long e, long f, long g, long h, long i, long j)
{
	zeroed = i;
	counter = (int)j + (int)a;
	zeroed += h + counter;
}

struct found {
	int counter, other_count, calls, same_address;
	long zeroed, a, sum, mixed, seen_by_other;
	double b, real;
	char name[8];
	int *where;
};
static struct found found[5];

/* Which threads have said where their copy of counter is. A thread's copy is
   given back when the thread ends, and another thread may then get the same
   memory, so each waits until all five have said it. */
static volatile char said[5];

static void *run(void *arg)
{
	long id = (long)arg, i;
	struct found *f = &found[id];
	int *p = &counter;

	for (i = 0; i < id * 3; i++) {
		counter += (int)id;
		zeroed += i;
		other_bump(1);
		calls();
	}
	name[1] = (char)('0' + id);
	pair.a += id;
	pair.b = pair.b * (double)id + other_real;
	other_array[id % 4] = id * 10;
	other_array[3] += counter;
	*p += 1;

	f->counter = counter;
	f->other_count = other_count;
	f->calls = calls();
	f->same_address = p == other_address() && p == &counter;
	f->zeroed = zeroed;
	f->a = pair.a;
	f->b = pair.b;
	f->real = other_real + pair.b / 2;
	f->sum = other_sum();
	f->mixed = mix(id, counter, zeroed, pair.b);
	f->seen_by_other = other_main_zeroed();
	for (i = 0; i < 8; i++)
		f->name[i] = name[i];
	f->where = p;
	spread(1, 2, 3, 4, 5, 6, 7, 8, 9, 10);
	f->zeroed += zeroed * 100000;
	said[id] = 1;
	while (!(said[0] && said[1] && said[2] && said[3] && said[4]))
		sched_yield();
	return f;
}

int main(void)
{
	void *threads[5];
	long i, j;
	int distinct = 1;

	for (i = 1; i <= 4; i++)
		pthread_create(&threads[i], 0, run, (void *)i);
	run((void *)0);
	for (i = 1; i <= 4; i++) {
		void *back;
		pthread_join(threads[i], &back);
		if (back != &found[i])
			distinct = 0;
	}
	for (i = 0; i < 5; i++) {
		struct found *f = &found[i];
		printf("%ld: counter %d other %d calls %d zeroed %ld pair %ld %.3f real %.3f sum %ld mixed %ld seen %ld name %s same %d\n",
		       i, f->counter, f->other_count, f->calls, f->zeroed, f->a, f->b, f->real, f->sum, f->mixed,
		       f->seen_by_other, f->name, f->same_address);
		for (j = 0; j < i; j++)
			if (found[j].where == f->where)
				distinct = 0;
	}
	printf("every thread has its own: %d\n", distinct);
	/* The first thread again: what the others did has not reached it. */
	printf("main: counter %d zeroed %ld other %d\n", counter, zeroed, other_count);
	return 0;
}
