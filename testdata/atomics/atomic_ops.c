/* Objects of _Atomic type under the operators of the language, with one
   thread: the values must be those of plain objects, which is what gcc's
   program prints too. */
#include <stdio.h>

#define SHOW(v) printf(" %lld", (long long)(v))

/* Every operator on an atomic object of an integer type. */
#define INT_OPS(T, tag) \
static _Atomic T g_##tag; \
static void ops_##tag(long long a, long long b) { \
	_Atomic T x; \
	_Atomic(T) y = (T)b; \
	T r; \
	printf(#tag " %lld %lld:", a, b); \
	x = a; SHOW(x); \
	x = (T)a; r = (x = b); SHOW(r); SHOW(x); \
	x = (T)a; r = (x += b); SHOW(r); SHOW(x); \
	x = (T)a; r = (x -= b); SHOW(r); SHOW(x); \
	x = (T)a; r = (x *= b); SHOW(r); SHOW(x); \
	x = (T)a; if ((T)b) { r = (x /= (T)b); SHOW(r); SHOW(x); x = (T)a; r = (x %= (T)b); SHOW(r); SHOW(x); } \
	x = (T)a; r = (x &= b); SHOW(r); SHOW(x); \
	x = (T)a; r = (x |= b); SHOW(r); SHOW(x); \
	x = (T)a; r = (x ^= b); SHOW(r); SHOW(x); \
	x = (T)a; r = (x <<= (b & 7)); SHOW(r); SHOW(x); \
	x = (T)a; r = (x >>= (b & 7)); SHOW(r); SHOW(x); \
	x = (T)a; r = x++; SHOW(r); SHOW(x); \
	x = (T)a; r = x--; SHOW(r); SHOW(x); \
	x = (T)a; r = ++x; SHOW(r); SHOW(x); \
	x = (T)a; r = --x; SHOW(r); SHOW(x); \
	x = (T)a; r = (x += x); SHOW(r); SHOW(x); \
	x = (T)a; r = (x = x + y); SHOW(r); \
	x = (T)a; r = (x += 2.75); SHOW(r); \
	x = (T)a; r = (x *= 0.5); SHOW(r); \
	x = (T)a; g_##tag = x; y = g_##tag; SHOW(y); \
	x = (T)a; SHOW(x + y); SHOW(x < y); SHOW(!x); SHOW(-x); SHOW(~x); SHOW(x ? 1 : 2); SHOW(x && y); \
	g_##tag = 0; \
	printf("\n"); \
}

INT_OPS(char, c)
INT_OPS(signed char, sc)
INT_OPS(unsigned char, uc)
INT_OPS(short, s)
INT_OPS(unsigned short, us)
INT_OPS(int, i)
INT_OPS(unsigned, u)
INT_OPS(long, l)
INT_OPS(unsigned long, ul)
INT_OPS(long long, ll)
INT_OPS(unsigned long long, ull)

static const long long vals[][2] = {
	{0, 1}, {1, -1}, {-1, 1}, {0x7f, 1}, {0x80, 0x80}, {0xff, 0x101}, {0x55, 0x0f},
	{0x7fff, 3}, {0x8000, -0x8000}, {0xffff, 0x10001}, {0x1234, 0x00ff},
	{0x7fffffff, 5}, {0x80000000LL, 0x80000000LL}, {0xffffffffLL, 0x100000001LL},
	{0x12345678, 0x0f0f0f0f}, {0x7fffffffffffffffLL, 7}, {-0x7fffffffffffffffLL - 1, -1},
	{0x0123456789abcdefLL, 0x00ff00ff00ff00ffLL}, {-2, -3}, {100, 7},
};

struct pair { short a, b; };
struct wide { int n; float f; };
struct holder { char tag; _Atomic int count; _Atomic(struct pair) both; _Atomic double ratio; };

static _Atomic _Bool flag;
static _Atomic float gf = 1.5f;
static _Atomic double gd = 2.5;
static _Atomic struct pair gp = {1, 2};
static int table[5] = {10, 20, 30, 40, 50};
static int *_Atomic cursor = table;
static _Atomic int counters[3] = {1, 2, 3};
static struct holder held = {'h', 7, {3, 4}, 0.25};
static const _Atomic int fixed = 99;
static _Atomic volatile long both_quals = 5;

static int take(int v) { return v * 2; }
static _Atomic int back(void) { static _Atomic int n = 40; return ++n; }
static double halve(_Atomic double v) { v /= 2; return v; }
static int through(_Atomic int *p, _Atomic int n) { *p += n; n++; return (*p)++ + n; }

int main(void)
{
	unsigned i;
	for (i = 0; i < sizeof vals / sizeof vals[0]; i++) {
		long long a = vals[i][0], b = vals[i][1];
		ops_c(a, b); ops_sc(a, b); ops_uc(a, b); ops_s(a, b); ops_us(a, b);
		ops_i(a, b); ops_u(a, b); ops_l(a, b); ops_ul(a, b); ops_ll(a, b); ops_ull(a, b);
	}

	/* _Bool */
	{
		_Atomic _Bool b = 0;
		printf("bool %d", b);
		b = 5; printf(" %d", b);
		b++; printf(" %d", b);
		b--; printf(" %d", b);
		b--; printf(" %d", b);
		b += 3; printf(" %d", b);
		b &= 2; printf(" %d", b);
		b |= 4; printf(" %d", b);
		b ^= 1; printf(" %d", b);
		flag = !flag; printf(" %d", flag);
		flag = flag + 0.5; printf(" %d", flag);
		printf(" %d %d\n", ++b, b--);
	}

	/* floating point */
	{
		_Atomic float f = 0.5f;
		_Atomic double d = 1.25;
		double r;
		f += 1; f *= 3; f -= 0.25f; f /= 2; printf("fp %g", f);
		r = f++; printf(" %g %g", r, f);
		r = --f; printf(" %g %g", r, f);
		d *= d; d += f; d -= 1e-3; d /= 4; printf(" %g", d);
		r = d--; printf(" %g %g", r, d);
		r = ++d; printf(" %g", r);
		gf = gf * 2 + d; gd += gf; gd = -gd; printf(" %g %g", gf, gd);
		d = f = 7; printf(" %g %g", f, d);
		f = 1e30f; f *= 1e30f; printf(" %g", f);
		d = 3; d += 2; i = d; printf(" %u", i);
		printf(" %g %d %d\n", halve(9.0), gf > gd, d ? 1 : 0);
	}

	/* pointers */
	{
		int *r;
		_Atomic(int *) p = table;
		int *_Atomic *pp = &cursor;
		r = p++; printf("ptr %d %d", *r, *p);
		r = ++p; printf(" %d", *r);
		p += 2; printf(" %d", *p);
		p -= 3; printf(" %d", *p);
		r = p--; printf(" %d %d", *r, *p);
		cursor += 4; printf(" %d", *cursor);
		(*pp)--; printf(" %d %d", **pp, cursor[1]);
		cursor = p; printf(" %d", cursor == table);
		p = 0; printf(" %d %d", !p, p == 0);
		printf(" %d\n", (int)(cursor - table));
	}

	/* structures, members, arrays, parameters, results */
	{
		struct pair local = {5, 6}, out;
		_Atomic struct pair ap = {7, 8};
		_Atomic struct wide aw, aw2 = {9, 0.5f};
		struct wide w;
		_Atomic int n = 3;
		out = gp; printf("agg %d %d", out.a, out.b);
		gp = local; out = gp; printf(" %d %d", out.a, out.b);
		gp = ap; out = gp; printf(" %d %d", out.a, out.b);
		aw = aw2; w = aw; printf(" %d %g", w.n, w.f);
		w.n = 11; aw = w; aw2 = aw; w = aw2; printf(" %d %g", w.n, w.f);
		held.count += 5; held.count++; printf(" %d", held.count);
		held.both = local; out = held.both; printf(" %d %d", out.a, out.b);
		held.ratio *= 8; printf(" %g %c", held.ratio, held.tag);
		counters[1] += counters[0]; counters[2]++; --counters[0];
		printf(" %d %d %d", counters[0], counters[1], counters[2]);
		for (i = 0; i < 3; i++) counters[i] <<= i;
		printf(" %d %d %d", counters[0], counters[1], counters[2]);
		printf(" %d", take(n)); printf(" %d", through(&n, n)); printf(" %d", n);
		printf(" %d %d", back(), back());
		printf(" %d", fixed + 1);
		both_quals += fixed; printf(" %ld", both_quals);
		n = (n, held.count); printf(" %d\n", n);
	}

	/* the types */
	{
		_Atomic int n = 1;
		__typeof__(n) same = 2;           /* atomic too */
		__typeof__((void)0, n) plain = 2; /* the type of a value is not qualified */
		_Atomic __typeof__(n) again = 3;
		printf("types %d %d %d", (int)sizeof n, (int)sizeof plain, (int)sizeof(_Atomic(char)));
		printf(" %d %d", _Generic(n, int: 1, default: 2), _Generic(&n, _Atomic int *: 1, int *: 2, default: 3));
		printf(" %d %d", _Generic(&plain, _Atomic int *: 1, int *: 2, default: 3), _Generic(&again, _Atomic int *: 1, int *: 2, default: 3));
		printf(" %d %d", _Generic(&same, _Atomic int *: 1, int *: 2, default: 3), _Generic(&same, int *: 2, default: 3));
		printf(" %d %d", _Generic(&plain, _Atomic int *: 1, default: 3), _Generic(&n, int *: 2, default: 3));
		printf(" %d\n", n + plain + again + same);
	}
	return 0;
}
