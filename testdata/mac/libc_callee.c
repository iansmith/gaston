typedef __builtin_va_list va_list;
#define va_start(ap, last) __builtin_va_start(ap, last)
#define va_copy(to, from) __builtin_va_copy(to, from)
#define va_end(ap) __builtin_va_end(ap)
int vprintf(const char *fmt, va_list ap);
int vsnprintf(char *buf, unsigned long n, const char *fmt, va_list ap);
int printf(const char *fmt, ...);

int say(const char *fmt, ...)
{
	va_list ap;
	int n;
	va_start(ap, fmt);
	n = vprintf(fmt, ap);
	va_end(ap);
	return n;
}

/* Formats twice, as code that sizes a buffer first does. */
int say2(char *buf, unsigned long size, const char *fmt, ...)
{
	va_list ap, ap2;
	int n;
	va_start(ap, fmt);
	va_copy(ap2, ap);
	n = vsnprintf(buf, 4, fmt, ap);
	if (n >= 4) n = vsnprintf(buf, size, fmt, ap2);
	va_end(ap2);
	va_end(ap);
	return n;
}
