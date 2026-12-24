// The attribute "mode" on the definition of an enumerated type gives the type
// the integer type of the mode (gcc): its size, its alignment and its sign in
// objects, members, bit-fields, arguments and results, with the constants
// still int.
int printf(const char *, ...);

typedef enum { a, b } __attribute__((__mode__(__QI__))) x;
enum e1 { c1, d1 } __attribute__((mode(HI)));
enum e2 { c2 = -1, d2 } __attribute__((mode(QI)));
enum e3 { c3, d3 } __attribute__((mode(DI)));
enum e4 { c4 = 200 } __attribute__((mode(QI)));
enum e5 { c5 } __attribute__((mode(word)));
enum e6 { c6 } __attribute__((mode(byte)));
enum e7 { c7 } __attribute__((mode(SI)));
enum __attribute__((mode(QI))) e8 { c8 };
enum e9 { c9 } __attribute__((mode(HI), packed));
enum e10 { c10 = -100, d10 = 100 } __attribute__((mode(HI)));
enum e11 { c11 } __attribute__((mode(pointer)));
enum e12 { c12 = 255 } __attribute__((mode(QI)));
enum e13 { c13, d13 = 77 } __attribute__((mode(TI)));
enum e14 { c14 = -5 } __attribute__((mode(TI)));
enum e15;
const enum e15 *fwd;
enum e15 { c15 = 3 } __attribute__((mode(QI)));

struct s { char c; enum e1 v; char d; x w; enum e3 l; enum e2 f : 3; enum e4 g : 8; enum e13 t; };

#define P(T) printf(#T ": size %d align %d %s\n", (int)sizeof(T), (int)_Alignof(T), (T)-1 < 0 ? "signed" : "unsigned")

enum e2 neg(enum e2 v) { return (enum e2)(v - 1); }
enum e4 wrap(enum e4 v) { return (enum e4)(v + 100); }
enum e13 wide(enum e13 v, int n) { return (enum e13)(v << n); }
long sum(x p, enum e1 q, enum e2 r, enum e3 s, enum e10 t) { return p + q + r + s + t; }

int main(void) {
	P(x); P(enum e1); P(enum e2); P(enum e3); P(enum e4); P(enum e5); P(enum e6); P(enum e7);
	P(enum e8); P(enum e9); P(enum e10); P(enum e11); P(enum e12); P(enum e13); P(enum e14); P(enum e15);
	printf("%d %d %d %d %d %d\n", (int)sizeof a, (int)sizeof c1, (int)sizeof c2, (int)sizeof c3, (int)sizeof c4, (int)sizeof c13);
	printf("%d %d %d\n", (int)sizeof(struct s), (int)_Alignof(struct s), (int)sizeof *fwd);

	x v = b; enum e2 w = c2; enum e4 u = c4;
	printf("%d %d %d %d\n", v, w, u, _Generic(v, unsigned char: 1, signed char: 2, char: 3, default: 0));
	printf("%d %d %d\n", _Generic((enum e1)0, unsigned short: 1, short: 2, default: 0),
		_Generic((enum e3)0, unsigned long: 1, long: 2, unsigned long long: 3, long long: 4, default: 0),
		_Generic((enum e2)0, unsigned char: 1, signed char: 2, char: 3, default: 0));

	// Values wrap as those of the type do.
	u = (enum e4)300; w = (enum e2)200;
	enum e1 h = (enum e1)70000;
	enum e10 i = (enum e10)40000;
	printf("%d %d %d %d\n", u, w, h, i);
	printf("%d %d %d\n", neg(c2), neg((enum e2)-128), wrap(c4));
	printf("%ld\n", sum(b, (enum e1)65535, c2, (enum e3)0x100000000, c10));

	// 128 bits
	enum e13 t = wide(d13, 100);
	printf("%lx %lx %d\n", (unsigned long)(t >> 64), (unsigned long)t, t > d13);
	enum e14 n = c14;
	printf("%d %d %lx\n", n < 0, (int)(n / 2), (unsigned long)((unsigned __int128)n >> 64));

	// members and bit-fields
	struct s o = { 1, (enum e1)65535, 2, b, (enum e3)-1, (enum e2)-3, c4, d13 };
	o.f = (enum e2)(o.f - 1);
	o.g = (enum e4)(o.g + 100);
	printf("%d %d %d %d %d %d %d %d\n", o.c, o.v, o.d, o.w, o.l == 0xffffffffffffffff, o.f, o.g, (int)o.t);

	// in a block, with the same tag
	{
		enum e1 { z = -1 } __attribute__((mode(DI)));
		enum e1 q = z;
		printf("%d %d %ld\n", (int)sizeof q, (enum e1)-1 < 0, (long)q);
	}
	enum e1 back = d1;
	printf("%d %d\n", (int)sizeof back, back);

	// arrays and pointers to them
	enum e4 arr[5] = { c4, c4, c4 };
	unsigned char *bytes = arr;
	bytes[4] = 9;
	printf("%d %d %d %d %d\n", (int)sizeof arr, arr[0], arr[3], arr[4], (int)(&arr[3] - arr));
	return 0;
}
