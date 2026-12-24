/* gcc declares these itself with warn_unused_result, if the program declares them as the library does. */
void *malloc(unsigned long); void *calloc(unsigned long, unsigned long); void *realloc(void *, unsigned long);
void *aligned_alloc(unsigned long, unsigned long); char *strdup(const char *); char *strndup(const char *, unsigned long);
void *alloca(unsigned long); void *memalign(unsigned long, unsigned long); unsigned long strlen(const char *);
void f(char *p)
{
	malloc(1);
	calloc(1, 1);
	realloc(p, 1);
	aligned_alloc(8, 8);
	strdup(p);
	strndup(p, 1);
	alloca(1);
	memalign(8, 8);
	strlen(p);
	__builtin_malloc(1);
	__builtin_strdup(p);
	__builtin_strlen(p);
	(void)malloc(1);
	p = malloc(1);
	void *(*q)(unsigned long) = malloc;
	q(1);
}
