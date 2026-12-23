/* Thread-local objects of every kind, seen by the main thread and by a second
 * one that starts with the initial values. */
int printf(const char *fmt, ...);
int pthread_create(unsigned long *t, void *attr, void *(*fn)(void *), void *arg);
int pthread_join(unsigned long t, void **ret);

struct pair { long a; char c; double d; struct { long x; long y[2]; } in; };

long shared = 100;
__thread long init = 11;
_Thread_local long zero;
static __thread long hidden = 12;
__thread char ch = 'c';
__thread char *str = "text";
__thread char buf[40] = "abc";
__thread long arr[5] = { 1, 2, 3, 4, 5 };
__thread double dbl = 1.5;
__thread struct pair pair = { 7, 'p', 2.5, { 8, { 9, 10 } } };
__thread long *ptr = &shared;
__thread long *elem = (long *)((char *)&shared + 8);
typedef void *(*thread_fn)(void *);
__thread thread_fn fnptr;
__thread unsigned char big[5000];
__thread long tentative;
__thread long tentative;
__thread long tentative = 13;
extern __thread long later;

static long counter(void)
{
	static __thread long n = 40;
	static _Thread_local long z;
	z += 2;
	return ++n + z;
}

static long other_counter(void)
{
	static __thread long n = 50;
	return ++n;
}

static long sum(long *p, long n)
{
	long i, s = 0;
	for (i = 0; i < n; i++) s += p[i];
	return s;
}

static void show(const char *who)
{
	printf("%s: %ld %ld %ld %c %s %s %ld %.2f\n", who, init, zero, hidden, ch, str, buf, sum(arr, 5), dbl);
	printf("%s: %ld %c %.2f %ld %ld %ld\n", who, pair.a, pair.c, pair.d, pair.in.x, pair.in.y[0], pair.in.y[1]);
	printf("%s: %ld %d %d %ld %ld %d\n", who, *ptr, (char *)elem == (char *)&shared + 8, fnptr == 0,
	       tentative, later, big[4999]);
}

static void change(long by)
{
	struct pair copy;
	long i;
	init += by; zero -= by; hidden = hidden * by; ch++; str++;
	buf[1] = 'X'; dbl = dbl / 2;
	for (i = 0; i < 5; i++) arr[i] = arr[i] * by;
	copy = pair; copy.a = by; copy.in.y[1] = -by; pair = copy;
	pair.c = 'q'; pair.in.y[0]++;
	*ptr += 1; ptr = &init;
	big[4999] = 200; tentative <<= 1; later--;
}

__thread long later = 14;

static void *thread(void *arg)
{
	long **addr = arg;
	show("thread");
	change(3);
	show("thread");
	printf("thread: %d %d\n", *addr != &init, **addr);
	**addr = 77;
	fnptr = thread;
	printf("thread: %ld %ld %ld\n", counter(), counter(), other_counter());
	return &init == ptr ? "own" : "shared";
}

int main(void)
{
	unsigned long t;
	void *ret;
	long *mine = &init;

	show("main");
	change(2);
	printf("main: %ld %ld %ld\n", counter(), counter(), other_counter());
	if (pthread_create(&t, 0, thread, &mine)) return 1;
	pthread_join(t, &ret);
	printf("%s\n", (char *)ret);
	show("main");
	printf("main: %ld %ld\n", counter(), other_counter());
	return 0;
}
