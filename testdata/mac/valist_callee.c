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

int size_of_va_list(void) { return sizeof(va_list); }

long vsum(int n, va_list ap)
{
	long r = 0;
	while (n-- > 0)
		r = r * 10 + va_arg(ap, long);
	return r;
}

long vpart(int n, va_list *ap)
{
	long r = 0;
	while (n-- > 0)
		r = r * 10 + va_arg(*ap, long);
	return r;
}

long vheld(struct holder *h)
{
	va_list mine;
	long r;
	va_copy(mine, h->ap);
	r = vsum(h->n, mine) * 2 + vsum(h->n, h->ap);
	va_end(mine);
	h->after = r % 7;
	return r;
}

long vmixed(const char *kinds, va_list ap)
{
	unsigned long r = 17;
	for (; *kinds; kinds++) {
		r *= 31;
		switch (*kinds) {
		case 'i': r += va_arg(ap, int); break;
		case 'c': r += va_arg(ap, int); break;
		case 'l': r += va_arg(ap, long); break;
		case 'd': r += (long)(va_arg(ap, double) * 8); break;
		case 'f': r += (long)(va_arg(ap, double) * 16); break;
		case 'p': r += va_arg(ap, const char *)[1]; break;
		case 'q': { __int128 q = va_arg(ap, __int128); r += (long)(q >> 64) * 3 + (long)q; break; }
		case 's': { struct small s = va_arg(ap, struct small); r += s.a * 5 + s.b; break; }
		case 't': { struct two t = va_arg(ap, struct two); r += t.a * 5 + t.b; break; }
		case 'b': { struct big b = va_arg(ap, struct big); r += b.a * 25 + b.b * 5 + b.c; break; }
		case 'h': { struct hfa h = va_arg(ap, struct hfa); r += (long)(h.a * 64 + h.b * 16 + h.c * 4); break; }
		case 'w': { struct wide w = va_arg(ap, struct wide); r += (long)(w.a >> 64) * 7 + (long)w.a; break; }
		}
	}
	return r;
}

long sum(int n, ...)
{
	va_list ap;
	long r;
	va_start(ap, n);
	r = vsum(n, ap);
	va_end(ap);
	return r;
}

long mixed(const char *kinds, ...)
{
	va_list ap;
	long r;
	va_start(ap, kinds);
	r = vmixed(kinds, ap);
	va_end(ap);
	return r;
}

long late(long a, long b, long c, long d, long e, long f, long g, long h, char i, short j, ...)
{
	va_list ap;
	long r = a + 2 * b + 3 * c + 4 * d + 5 * e + 6 * f + 7 * g + 8 * h + 9 * i + 10 * j;
	va_start(ap, j);
	r = r * 31 + va_arg(ap, int);
	r = r * 31 + (long)(va_arg(ap, double) * 4);
	r = r * 31 + va_arg(ap, long);
	va_end(ap);
	return r;
}

double fsum(int n, ...)
{
	va_list ap;
	double r = 0;
	va_start(ap, n);
	while (n-- > 2)
		r += va_arg(ap, double);
	r += va_arg(ap, double);       /* was a float */
	r += va_arg(ap, long double);  /* is a double on macOS */
	va_end(ap);
	return r;
}
