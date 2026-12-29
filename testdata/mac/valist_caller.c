/* A va_list goes from one compiler's function to the other's: on macOS it is
 * a pointer to the next argument, in one register or 8 bytes of a structure. */
void putl(long v);
void putd(double v);

typedef __builtin_va_list va_list;
#define va_start(ap, last) __builtin_va_start(ap, last)
#define va_arg(ap, type) __builtin_va_arg(ap, type)
#define va_copy(to, from) __builtin_va_copy(to, from)
#define va_end(ap) __builtin_va_end(ap)

struct small { char a; short b; };
struct two { long a, b; };
struct big { long a, b, c; };
struct hfa { float a, b, c; };
struct wide { __int128 a; };
struct holder { int n; va_list ap; long after; };

long vsum(int n, va_list ap);
long vpart(int n, va_list *ap);
long vheld(struct holder *h);
long vmixed(const char *kinds, va_list ap);
long sum(int n, ...);
long mixed(const char *kinds, ...);
long late(long a, long b, long c, long d, long e, long f, long g, long h, char i, short j, ...);
double fsum(int n, ...);
int size_of_va_list(void);

/* the callee's functions take the list that this file starts */
static long sum_through(int n, ...)
{
	va_list ap, again;
	long r;
	va_start(ap, n);
	va_copy(again, ap);
	r = vsum(n, ap);
	r = r * 1000 + vsum(n, again); /* the copy starts where the first did */
	va_end(again);
	va_end(ap);
	return r;
}

/* the callee takes two, this file the rest */
static long shared(int n, ...)
{
	va_list ap;
	long r;
	va_start(ap, n);
	r = vpart(2, &ap);
	for (n -= 2; n > 0; n--)
		r = r * 10 + va_arg(ap, long);
	va_end(ap);
	return r;
}

static long held(int n, ...)
{
	struct holder h;
	long r;
	h.n = n;
	h.after = 99;
	va_start(h.ap, n);
	r = vheld(&h);
	va_end(h.ap);
	return r + h.after;
}

static long mixed_through(const char *kinds, ...)
{
	va_list ap;
	long r;
	va_start(ap, kinds);
	r = vmixed(kinds, ap);
	va_end(ap);
	return r;
}

int main(void)
{
	struct small s = { 'q', -1234 };
	struct two t = { 0x1111222233334444, -5 };
	struct big b = { 7, 8, 9 };
	struct hfa h = { 1.5f, 2.25f, -3.0f };
	struct wide w = { ((__int128)0x0123456789abcdef << 64) | 0x0fedcba987654321 };
	__int128 i128 = ((__int128)-2 << 64) | 77;
	long (*volatile psum)(int, ...) = sum;
	long (*volatile pmixed)(const char *, ...) = mixed;

	putl(sizeof(va_list));
	putl(size_of_va_list());
	putl(sizeof(struct holder));

	putl(sum(0));
	putl(sum(3, 1L, 2L, 3L));
	putl(sum(12, 1L, 2L, 3L, 4L, 5L, 6L, 7L, 8L, 9L, 10L, 11L, 12L));
	putl(psum(4, 10L, 20L, 30L, 40L)); /* through a pointer, the same */
	putl(sum_through(5, 1L, 2L, 3L, 4L, 5L));
	putl(shared(5, 1L, 2L, 3L, 4L, 5L));
	putl(held(3, 100L, 200L, 300L));

	/* every kind of argument: i int, l long, d double, c a char promoted, f a
	 * float promoted, s/t/b/h/w the structures, q an __int128, p a pointer */
	putl(mixed("ildcf", 5, 1L << 40, 2.5, 'x', 0.75f));
	putl(mixed("stbhw", s, t, b, h, w));
	putl(mixed("iqiqlw", 1, i128, 2, i128 + 1, 3L, w));
	putl(mixed("dddddddddd", 1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0, 8.0, 9.0, 10.0));
	putl(mixed("isdtlbfhiq", -1, s, 0.5, t, 9L, b, 1.25f, h, 3, i128));
	putl(mixed("p", "abc"));
	putl(pmixed("ihdb", 6, h, -8.0, b));
	putl(mixed_through("idsqtbhw", 42, 3.5, s, i128, t, b, h, w));

	/* named arguments on the stack, then the unnamed ones after them */
	putl(late(1, 2, 3, 4, 5, 6, 7, 8, 'c', -7, 100, 2.0, 300L));
	putd(fsum(4, 0.5, 1.5, 2.0f, (long double)4));
	return 0;
}
