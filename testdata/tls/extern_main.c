/* Thread-locals defined in another file (extern_defs.c). */
int printf(const char *fmt, ...);
int pthread_create(unsigned long *t, void *attr, void *(*fn)(void *), void *arg);
int pthread_join(unsigned long t, void **ret);

extern __thread long given;
extern _Thread_local long table[4];
extern __thread long unused;
__thread long local = 5;
long bump(long by);
long *where(void);

static void *work(void *who)
{
	extern __thread long zeroed;
	given += 2;
	table[3] = given;
	zeroed++;
	printf("%s: %ld %ld %ld %ld %d\n", (char *)who, bump(10), table[1], zeroed, local++, where() == &given);
	return &given;
}

int main(void)
{
	unsigned long t;
	void *theirs;
	work("main");
	work("main");
	if (pthread_create(&t, 0, work, "thread")) return 1;
	pthread_join(t, &theirs);
	printf("%d\n", theirs == &given);
	return 0;
}
