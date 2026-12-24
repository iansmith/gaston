// __builtin_NAME is the library function NAME for every library function
// that gcc has as a built-in function, with gcc's prototype for it.
int printf(const char *, ...);

static int fmt(char *buf, unsigned long n, const char *f, ...)
{
	__builtin_va_list ap;
	__builtin_va_start(ap, f);
	int r = __builtin_vsnprintf(buf, n, f, ap);
	__builtin_va_end(ap);
	return r;
}

int main(void)
{
	char buf[32], dst[32];
	const char *s = "hello, world";
	int e;

	// <string.h>
	printf("%lu %lu %lu\n", __builtin_strcspn(s, ","), __builtin_strspn(s, "leh"), __builtin_strnlen(s, 5));
	printf("%s %s %d\n", __builtin_strpbrk(s, "wo"), __builtin_strrchr(s, 'o'), __builtin_strncasecmp("HeLLo", s, 5));
	printf("%d %d\n", __builtin_bcmp(s, "help", 3), __builtin_memcmp(s, "help", 4) < 0);
	char *end = __builtin_mempcpy(dst, s, 5);
	*end = 0;
	printf("%s %d %s\n", dst, (int)(__builtin_stpcpy(buf, "abc") - buf), buf);
	// <ctype.h>
	printf("%c %c %d %d %d\n", __builtin_toupper('a'), __builtin_tolower('Q'), __builtin_isdigit('7') != 0,
		__builtin_isalpha('7') != 0, __builtin_isspace(' ') != 0);
	// <stdlib.h>
	printf("%lld %ld %d\n", __builtin_llabs(-5000000000LL), __builtin_labs(-7L), __builtin_abs(-3));
	// <math.h>: the arguments convert as the prototypes say
	printf("%g %g %g %g\n", __builtin_sqrt(16), __builtin_pow(2, 10), __builtin_floor(-2.5), __builtin_fmod(7, 4));
	printf("%g %g %ld %g\n", (double)__builtin_sqrtf(2.25f), (double)__builtin_ldexpl(1, 4), __builtin_lround(2.5),
		__builtin_frexp(48, &e));
	printf("%d %g %g\n", e, __builtin_hypot(3, 4), __builtin_trunc(-7.9));
	// <stdio.h>
	printf("%d %s\n", fmt(buf, sizeof buf, "%d-%s", 42, "x"), buf);
	printf("%d\n", __builtin_snprintf(buf, 4, "%s", s));
	__builtin_putchar('o');
	__builtin_puts("k");
	// sizeof sees the types of the prototypes
	printf("%d %d %d %d\n", (int)sizeof __builtin_strlen(s), (int)sizeof __builtin_llabs(1), (int)sizeof __builtin_sqrtf(1),
		(int)sizeof __builtin_isdigit(1));
	return 0;
}
