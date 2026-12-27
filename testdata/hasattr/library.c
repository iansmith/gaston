/* __builtin_has_attribute: of the library functions and the other built-in
   functions, which have attributes that the program does not write. The answers
   are those of gcc 13 (TestHasAttributeBuiltin). */
#define YES(...) _Static_assert(__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define NO(...) _Static_assert(!__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define A __attribute__
void *memcpy(void*,const void*,unsigned long);
YES(memcpy, nonnull)
YES(memcpy, leaf)
YES(*memcpy, nonnull)
YES(*memcpy, nothrow)
YES(typeof(memcpy), nonnull)
NO(typeof(memcpy), nothrow)
NO(&memcpy, nonnull)
YES((memcpy), nothrow)
void abort(void);
YES(abort, noreturn)
NO(*abort, noreturn)
NO(*abort, cold)
NO(*__builtin_abort, noreturn)
char *strchr(char*,int,int);
NO(strchr, nonnull)
NO(strchr, pure)
NO(strchr, nothrow)
static double sin(double);
NO(sin, nothrow)
static double sin(double x){return x;}
NO(sin, nothrow)
NO(sin, leaf)
unsigned long strlen(const char*s){return 0;}
YES(strlen, nothrow)
YES(strlen, pure)
YES(*strlen, pure)
int abs(int);
YES(abs, const)
NO(*abs, const)
NO(*__builtin_abs, const)
YES(__builtin_abs, const)
long labs(long) A((pure));
YES(labs, const)
NO(labs, pure)
int puts(const char*) A((nonnull,noinline));
YES(puts, nonnull)
YES(puts, noinline)
NO(__builtin_puts, noinline)
int printf(const char*,...) A((format(scanf,1,2)));
NO(printf, format(printf,1,2))
YES(printf, format(scanf,1,2))
YES(printf, nonnull(1))
NO(printf, nonnull)
void *malloc();
NO(malloc, malloc)
NO(malloc, alloc_size(1))
void *calloc(unsigned long,unsigned long) A((alloc_size(1)));
YES(calloc, alloc_size(2))
typedef int PF(const char*,...); PF scanf;
YES(scanf, format)
int strcmp(const char*,const char*) asm("x");
YES(strcmp, pure)
YES(__atomic_load_n, nothrow)
YES(__sync_synchronize, nothrow)
YES(__atomic_load_4, nothrow)
YES(__sync_fetch_and_add, nothrow)
YES(__sync_fetch_and_add_4, leaf)
void *c1(int*,int) A((const,unused,cold,nonnull,weak)); void n1(void) A((noreturn,unused,weak)); void *p1(int) A((pure,unused)); _Noreturn void n2(int*) A((unused,nonnull));
NO(*c1, unused)
NO(*c1, cold)
YES(*c1, nonnull)
NO(*c1, weak)
NO(*n1, unused)
NO(*n1, weak)
YES(*p1, unused)
YES(*p1, pure)
NO(*n2, unused)
YES(*n2, nonnull)
YES(**p1, unused)
YES(**c1, nonnull)
YES(*(p1), unused)
int printf(const char*,...) A((format(scanf,1,2)));
NO(printf, format(printf,1,2))
int g(const char*,...) A((format(printf,1,2))); int g(const char*,...) A((format(scanf,1,2)));
YES(g, format(printf,1,2))
NO(g, format(scanf,1,2))
int h(const char*,...) A((format(printf,1,2),format(scanf,1,2)));
YES(h, format(printf,1,2))
NO(h, format(scanf,1,2))
void abort(void) A((hot));
NO(abort, hot)
YES(abort, cold)
int isalpha(int) A((const));
NO(isalpha, const)
YES(isalpha, pure)
void exit(int) A((returns_twice));
NO(exit, returns_twice)
void f(void) { extern int toupper(int);
YES(toupper, pure) }
NO(*c1, unused)
NO(*c1, nothrow)
NO(*c1, const)
YES(*c1, nonnull)
NO(*c1, noreturn)
YES(**p1, unused)
NO(**p1, nothrow)
NO(**p1, const)
NO(**p1, nonnull)
NO(**p1, noreturn)
NO(*&n1, unused)
NO(*&n1, nothrow)
NO(*&n1, const)
NO(*&n1, nonnull)
NO(*&n1, noreturn)
NO(***&c1, unused)
NO(***&c1, nothrow)
NO(***&c1, const)
YES(***&c1, nonnull)
NO(***&c1, noreturn)
NO(*__builtin_abs, unused)
NO(*__builtin_abs, nothrow)
NO(*__builtin_abs, const)
NO(*__builtin_abs, nonnull)
NO(*__builtin_abs, noreturn)
NO(**__builtin_strlen, unused)
YES(**__builtin_strlen, nothrow)
NO(**__builtin_strlen, const)
YES(**__builtin_strlen, nonnull)
NO(**__builtin_strlen, noreturn)
NO(*&__builtin_abort, unused)
NO(*&__builtin_abort, nothrow)
NO(*&__builtin_abort, const)
NO(*&__builtin_abort, nonnull)
NO(*&__builtin_abort, noreturn)
/* Nested functions with their names. */
void outer(void)
{
	{
		int isalpha(int x) { return x; }
		NO(isalpha, pure)
		NO(isalpha, nothrow)
	}
	YES(isalpha, pure)
	int in(int x) { YES(isalpha, pure) return x; }
	auto int cold(int) A((cold));
	int cold(int x) { return in(x); }
	YES(cold, cold)
	NO(in, cold)
	int bound(int *p) A((nonnull));
	YES(typeof(bound), nonnull)
	cold(1);
}
