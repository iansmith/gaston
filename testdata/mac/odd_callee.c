typedef __int128 i128;
struct wide { i128 a; };
struct aligned { long a, b; } __attribute__((aligned(16)));

static long fold(i128 v) { return (long)(v >> 64) * 3 + (long)v; }

long after_one(int a, i128 b, long c) { return a * 7 + fold(b) + c * 11; }
long after_three(long a, long b, long c, i128 d, long e, long f) { return a + 2 * b + 3 * c + fold(d) + 5 * e + 7 * f; }
long in_struct(char a, struct wide b, long c) { return a * 7 + fold(b.a) + c * 11; }
long by_alignment(char a, struct aligned b, long c) { return a * 7 + b.a * 3 + b.b + c * 11; }
long last_registers(long a, long b, long c, long d, long e, long f, long g, i128 h, long i)
{
	return a + 2 * b + 3 * c + 4 * d + 5 * e + 6 * f + 7 * g + fold(h) + 9 * i;
}
long split(long a, long b, long c, long d, long e, long f, long g, long h, char i, i128 j, char k)
{
	return a + 2 * b + 3 * c + 4 * d + 5 * e + 6 * f + 7 * g + 8 * h + 9 * i + fold(j) + 13 * k;
}
long unnamed(int n, ...)
{
	__builtin_va_list ap;
	long r = n;
	__builtin_va_start(ap, n);
	r = r * 31 + __builtin_va_arg(ap, int);
	r = r * 31 + fold(__builtin_va_arg(ap, i128));
	r = r * 31 + __builtin_va_arg(ap, int);
	r = r * 31 + fold(__builtin_va_arg(ap, struct wide).a);
	__builtin_va_end(ap);
	return r;
}
