/* A program that loads libraries, with threads that were there before. It
 * includes no header: the C library is the host's or musl's. */
typedef unsigned long size_t, pthread_t;
int printf(const char *, ...);
int fflush(void *);
int strcmp(const char *, const char *);
char *strrchr(const char *, int);
void *dlopen(const char *, int);
void *dlsym(void *, const char *);
int dlclose(void *);
char *dlerror(void);
int pthread_create(pthread_t *, const void *, void *(*)(void *), void *);
int pthread_join(pthread_t, void **);
int sched_yield(void);
int *__errno_location(void);
#define NOW 2
#define GLOBAL 0x100

struct info { const char *file; void *base; const char *name; void *addr; };
int dladdr(const void *, struct info *);
struct phdr { unsigned type, flags; unsigned long offset, vaddr, paddr, filesz, memsz, align; };
struct object { unsigned long base; const char *name; const struct phdr *phdr; unsigned short n; };
int dl_iterate_phdr(int (*)(struct object *, size_t, void *), void *);

enum { THREADS = 4 };
static int stage, waiting, sums[THREADS];
static int (*bump1)(int), (*bump2)(int);
static void (*fail1)(int);
__thread int mine = 5;

static void reach(int s)
{
	__atomic_fetch_add(&waiting, 1, __ATOMIC_SEQ_CST);
	while (__atomic_load_n(&stage, __ATOMIC_SEQ_CST) < s)
		sched_yield();
}

/* Started before the libraries are there: their variables have to come to life
 * in a thread that has no room for them yet. */
static void *worker(void *arg)
{
	int n = (int)(long)arg, i;
	mine += n;
	reach(1);
	for (i = 0; i < 100; i++)
		sums[n] = bump1(1);
	fail1(n + 1);
	reach(2);
	for (i = 0; i < 10; i++)
		sums[n] += bump2(n);
	if (*__errno_location() != n + 1)
		sums[n] = -1;
	sums[n] += mine;
	return 0;
}

static void go(int s)
{
	while (__atomic_load_n(&waiting, __ATOMIC_SEQ_CST) < s * THREADS)
		sched_yield();
	__atomic_store_n(&stage, s, __ATOMIC_SEQ_CST);
}

static const char *base(const char *path)
{
	const char *s = strrchr(path, '/');
	return s ? s + 1 : path;
}

void *need(void *p) { if (!p) { printf("%s\n", dlerror()); fflush(0); } return p; }

/* The C library's abs, covered. */
int abs(int x)
{
	static int (*next)(int);
	if (!next)
		next = (int (*)(int))need(dlsym((void *)-1L /* RTLD_NEXT */, "abs"));
	return next(x) + 1000;
}

static int look(struct object *o, size_t size, void *arg)
{
	int i, code = 0, tls = 0, dynamic = 0, frames = 0;
	unsigned long f = (unsigned long)bump1;
	if (strcmp(base(o->name), "plug1.so"))
		return 0;
	for (i = 0; i < o->n; i++) {
		const struct phdr *p = o->phdr + i;
		code += p->type == 1 && p->flags == 5 && f - o->base - p->vaddr < p->memsz;
		tls += p->type == 7 && p->align == 64;
		dynamic += p->type == 2;
		frames += p->type == 0x6474e550;
	}
	printf("%s: code %d tls %d dynamic %d frames %d\n", base(o->name), code, tls, dynamic, frames);
	return 1;
}

int main(void)
{
	pthread_t t[THREADS];
	struct info in;
	void *one, *two, *self;
	int i;
	for (i = 0; i < THREADS; i++)
		pthread_create(&t[i], 0, worker, (void *)(long)i);
	if (!(one = need(dlopen("./plug1.so", NOW))))
		return 1;
	bump1 = (int (*)(int))need(dlsym(one, "bump1"));
	fail1 = (void (*)(int))need(dlsym(one, "fail1"));
	go(1);
	if (!(two = need(dlopen("./plug2.so", NOW | GLOBAL))))
		return 1;
	bump2 = (int (*)(int))need(dlsym(two, "bump2"));
	go(2);
	for (i = 0; i < THREADS; i++)
		pthread_join(t[i], 0);
	for (i = 0; i < THREADS; i++)
		printf("thread %d: %d\n", i, sums[i]);
	printf("main: %d %d %d\n", bump1(1), bump2(1), mine);
	printf("value1: %d\n", *(int *)dlsym(one, "value1"));
	printf("next: %d\n", ((int (*)(int))need(dlsym(one, "covered1")))(-3));
	printf("found: %d\n", dl_iterate_phdr(look, 0));

	printf("dladdr: %d", dladdr((void *)bump1, &in));
	printf(" %s %s %d\n", base(in.file), in.name, in.addr == (void *)bump1);
	printf("dladdr: %d", dladdr((void *)need, &in));
	printf(" %s %d\n", in.name, in.addr == (void *)need);
	self = dlopen(0, NOW);
	printf("self: %d, global: %d, local: %d\n", dlsym(self, "need") == (void *)need, dlsym(self, "shared2") == dlsym(two, "shared2"), dlsym(self, "shared1") != 0);
	printf("none: %d %d\n", dlsym(one, "nothing") != 0, dlopen("./nothing.so", NOW) != 0);
	fflush(0);
	return 0;
}
