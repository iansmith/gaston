/* The types of enumerations and their constants, with values above LONG_MAX.
   An enumeration has the first of unsigned int, int, unsigned long and long
   that holds all its values; its constants are int if all of them fit, else
   they have the type of the enumeration. Up to the "}" each has a type of its
   own: int if it fits, else that of its expression, or a wider one than that
   of the constant before it. */
int printf(const char *, ...);
#define N(x) _Generic((x), int: 1, unsigned: 2, long: 3, unsigned long: 4, default: 9)
#define E(e, x) printf(#e " %d %d " #x " %d %d %d\n", N((enum e)0), (int)sizeof(enum e), N(x), (int)sizeof(x), (x) > 0)

enum a { A1 = 1, A2 = 0xffffffffffffffff, A3 = 0x7fffffffffffffff, A4 = 0x80000000, A5 = 0xffffffff };
enum b { B1 = -1, B2 = 0x80000000, B3 = 5 };
enum c { C1 = 0xffffffff, C2 = 3 };
enum d { D1 = 0x7fffffffffffffff, D2, D3 };
enum e { E1 = 0x7fffffff, E2, E3 = 0xffffffff, E4 };
enum f { F1 = 0x7fffffffffffffff, F2 = -1 };
enum g { G1 = 1ull << 63, G2 };
enum h { H1 = 1L, H2 = (char)3, H3 = 7ull };
enum __attribute__((packed)) p { P1 = 0xffffffffffffffff, P2 = 1 };
enum q { Q1 = 0x7fffffffu, Q2 };
enum r { R1 = -0x80000000L, R2 = -0x80000001L };
enum m { M1 = 0xffffffffffffffff } __attribute__((mode(DI)));
enum w { W1 = (unsigned __int128)0xfffffffffffffff0 + 3, W2 };

enum { i0 = 5ul, i1 = N(i0), i2 = 0xffffffffu, i3 = N(i2), i4 = 0xffffffffffffffffu, i5 = N(i4), i6 = 0x7fffffff, i7,
       i8 = N(i7), i9 = 0xffffffff, i10, i11 = N(i10), i12 = 0x7fffffffu, i13, i14 = N(i13), i15 = 0x80000000L,
       i16 = N(i15), i17 = 0x80000000L, i18, i19 = N(i18), i20 = 0xfffffffeu, i21, i22 = N(i21), i23 = 0x7ffffffe,
       i24, i25 = N(i24), i26 = sizeof(i4), i27 = i4 > 0 };
enum { j0 = -1L, j1 = N(j0), j2 = -0x80000001L, j3 = N(j2), j4 = -0x80000001L, j5, j6 = N(j5) };

struct s { enum a v; enum p w; enum d f : 64; };
static enum a table[] = { [A1] = A2, A4 };
static unsigned long above(enum a v) { return v / 2; }

int main(void)
{
	E(a, A1); E(a, A2); E(a, A3); E(a, A4); E(a, A5); E(b, B1); E(b, B2); E(b, B3); E(c, C1); E(c, C2);
	E(d, D1); E(d, D2); E(d, D3); E(e, E1); E(e, E2); E(e, E3); E(e, E4); E(f, F1); E(f, F2); E(g, G1); E(g, G2);
	E(h, H1); E(h, H2); E(h, H3); E(q, Q1); E(q, Q2); E(r, R1); E(r, R2); E(w, W1); E(w, W2);
	printf("%d %d %d %d\n", (int)sizeof(enum p), P1 > 0, (int)sizeof(enum m), M1 > 0);
	printf("%d %d %d %d %d %d %d %d %d %d %d %d\n", (int)i1, (int)i3, (int)i5, (int)i8, (int)i11, (int)i14, (int)i16,
	       (int)i19, (int)i22, (int)i25, (int)i26, (int)i27);
	printf("%d %d %d\n", (int)j1, (int)j3, (int)j6);
	struct s s = { A2, P1, D2 };
	printf("%d %d %d %d %lu\n", (int)sizeof s, s.v == A2, s.w > 5, s.f > 0, (unsigned long)s.f);
	printf("%lu %lu %lu %lu\n", (unsigned long)table[1], (unsigned long)table[2], above(A2), (unsigned long)(A2 / 3 + G2 % 10));
	printf("%g %d\n", (double)A2, table[1] > (enum a)A3);
	switch (s.v) { case A1: printf("one\n"); break; case A2: printf("top\n"); break; case A3: printf("half\n"); }
	{
		enum { L = 0xffffffffffffffff, K = L >> 60 };
		printf("%d %d %d\n", L > 0, (int)K, (int)sizeof K);
	}
	return 0;
}
