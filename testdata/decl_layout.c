// Attributes and bit-fields in the positions a declaration allows, and the
// sizes, offsets and values that follow.
#include <stdarg.h>
int printf(const char *, ...);

#define OFF(T, m) ((int)((char *)&((T *)0)->m - (char *)0))
#define ALIGNED(p, n) ((unsigned long)(p) % (n) == 0)

struct flags { unsigned a : 3, b : 7; int c : 5, : 0, d : 9; unsigned char e : 1, f : 7; _Bool g : 1; };
struct wide { long x : 40, y : 30; int z; };
struct negative { signed char a : 3; short b : 9, c; };

struct member_aligned { char c; int x __attribute__((__aligned__(16))), y; };
struct prefix_aligned { char c; __attribute__((aligned(8))) char d, e; };
struct tail_aligned { char c; } __attribute__((__aligned__(32)));
struct __attribute__((aligned(8))) tag_aligned { char c; };
struct alignas_member { char c; _Alignas(16) int v; char d; };
typedef struct { char c; short s; } __attribute__((aligned(16))) aligned_t;
struct holder { char c; aligned_t t; struct tail_aligned u; };

struct packed_all { char c; long l; short s; } __attribute__((__packed__));
struct packed_member { char c; long l __attribute__((packed)); int i; };
struct packed_specifier { char c; __attribute__((packed)) int i, j; short s; };
struct packed_aligned { char c; long l; } __attribute__((packed, aligned(4)));
struct packed_bits { char c; int a : 20 __attribute__((packed)), b : 9 __attribute__((packed)); };
struct nested { char c; struct { char d; int i; } __attribute__((packed)) in; char e; };

static char g1 __attribute__((__aligned__(64))), g2;
static __attribute__((aligned(32))) int g3 = 3, g4[2] = {4, 5};
int g5 __attribute__((aligned(128))) = 5;

static int sum(short (*p)[6]) { int s = 0; for (int i = 0; i < 6; i++) s += (*p)[i] + p[1][i]; return s; }

struct pair { int a, b; };
static int pairs(int n, ...) {
	struct pair t = {0, 0};
	va_list ap;
	va_start(ap, n);
	while (n--) { struct pair p = va_arg(ap, __typeof__(t)); t.a += p.a; t.b += p.b; }
	int last = va_arg(ap, typeof(t.a));
	va_end(ap);
	return t.a * 100 + t.b * 10 + last;
}

int main(void) {
	printf("%d %d %d\n", (int)sizeof(struct flags), (int)sizeof(struct wide), (int)sizeof(struct negative));
	struct flags f = {5, 100, -9, -200, 1, 77, 1};
	f.b += 30; f.a--; f.d++;
	printf("%d %d %d %d %d %d %d\n", f.a, f.b, f.c, f.d, f.e, f.f, f.g);
	struct wide w = {-5, 1 << 28, 7};
	printf("%ld %ld %d\n", (long)w.x, (long)w.y, w.z);
	struct negative n = {-4, -256, -1};
	printf("%d %d %d\n", n.a, n.b, n.c);

	printf("%d %d %d\n", (int)sizeof(struct member_aligned), OFF(struct member_aligned, x), OFF(struct member_aligned, y));
	printf("%d %d %d\n", (int)sizeof(struct prefix_aligned), OFF(struct prefix_aligned, d), OFF(struct prefix_aligned, e));
	printf("%d %d %d\n", (int)sizeof(struct tail_aligned), (int)sizeof(struct tag_aligned), (int)_Alignof(struct tail_aligned));
	printf("%d %d %d\n", (int)sizeof(struct alignas_member), OFF(struct alignas_member, v), OFF(struct alignas_member, d));
	printf("%d %d %d %d\n", (int)sizeof(aligned_t), (int)sizeof(struct holder), OFF(struct holder, t), OFF(struct holder, u));

	printf("%d %d %d\n", (int)sizeof(struct packed_all), OFF(struct packed_all, l), OFF(struct packed_all, s));
	printf("%d %d %d\n", (int)sizeof(struct packed_member), OFF(struct packed_member, l), OFF(struct packed_member, i));
	printf("%d %d %d %d\n", (int)sizeof(struct packed_specifier), OFF(struct packed_specifier, i), OFF(struct packed_specifier, j), OFF(struct packed_specifier, s));
	printf("%d %d\n", (int)sizeof(struct packed_aligned), OFF(struct packed_aligned, l));
	printf("%d %d %d\n", (int)sizeof(struct nested), OFF(struct nested, in.i), OFF(struct nested, e));
	struct packed_member pm = {1, 0x1122334455667788, 9};
	pm.l++;
	printf("%d %lx %d\n", pm.c, pm.l, pm.i);
	struct packed_bits pb = {1, -300000, 200};
	printf("%d %d %d %d\n", (int)sizeof pb, pb.c, pb.a, pb.b);

	struct member_aligned l1 = {1, 2, 3};
	int l2 __attribute__((aligned(16))) = 6, l3 = 7;
	static struct tail_aligned l4 = {8};
	printf("%d %d %d %d\n", ALIGNED(&g1, 64), ALIGNED(&g3, 32), ALIGNED(g4, 32), ALIGNED(&g5, 128));
	printf("%d %d %d\n", ALIGNED(&l1, 16), ALIGNED(&l2, 16), ALIGNED(&l1.x, 16));
	printf("%d %d %d %d %d %d %d\n", g1 + g2, g3, g4[1], g5, l1.y, l2 + l3, l4.c);

	short m[2][6] = {{1, 2, 3, 4, 5, 6}, {10, 20, 30, 40, 50, 60}}, (*p)[6] = m, (*q[2])[6] = {m + 1, m};
	p++;
	printf("%d %d %d %d\n", (int)sizeof *p, (*p)[2], sum(m), (*q[1])[3]);

	__signed__ char sc = -1; __const__ unsigned char uc = 255; char __const *str = "ok"; __volatile int v = 4;
	printf("%d %d %s %d\n", sc < 0, uc > 0, str, v);
	struct pair a = {1, 2}, b = {3, 4};
	printf("%d\n", pairs(2, a, b, 5));
	return 0;
}
