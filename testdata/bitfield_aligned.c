/* The aligned attribute on a bit-field: gcc starts the bit-field at a
   boundary of that many bytes, in a packed struct too, places it from there by
   the usual rules, and the struct is aligned at least as much. The attribute
   after one declarator of several is that declarator's. Each line has the
   size and alignment of a type and, for each member, its first bit and its
   width, found by storing into it. */
int printf(const char *, ...);
void *memset(void *, int, unsigned long);
#define A(n) __attribute__((aligned(n)))
#define POS(T, f) do { T v; memset(&v, 0, sizeof v); v.f = -1; int first = -1, n = 0; \
	for (int i = 0; i < (int)sizeof v * 8; i++) if (((unsigned char *)&v)[i / 8] >> (i % 8) & 1) { if (first < 0) first = i; n++; } \
	memset(&v, 0xff, sizeof v); v.f = 0; int clear = 0; \
	for (int i = 0; i < (int)sizeof v * 8; i++) clear += !(((unsigned char *)&v)[i / 8] >> (i % 8) & 1); \
	printf(" " #f "@%d+%d%s", first, n, clear == n ? "" : "!"); } while (0)
#define HEAD(T) printf(#T ": size %d align %d", (int)sizeof(T), (int)_Alignof(T))
struct t1 { char a; int bf : 5 A(16); char z; };
struct t2 { char a; int b A(16); char bf : 3 A(8); char z; };
struct t3 { int a : 3; int b : 5 A(4); int c : 2; };
struct t4 { char a; int bf : 5 A(2); char z; };
struct t5 { char a; int bf : 5 A(1); char z; };
struct t6 { int a : 3; int b : 5 A(8); int c : 2 A(8); long d : 4; };
struct t7 { char a; short b : 4 A(4), c : 4; char z; };
struct t8 { char a; int bf : 5 A(16); char z; } __attribute__((packed));
struct t9 { char a; long long bf : 40 A(16); int c : 3; };
struct t10 { int a : 3 A(8); int b : 3; };
union u1 { char a; int bf : 5 A(16); };
struct t11 { char a; unsigned bf : 5 A(4); unsigned g : 28; };
struct t12 { int a : 3; int b : 5 __attribute__((aligned)); char z; };
struct t13 { char a; int b : 30 A(2); char z; };
struct t14 { int a : 3; int b : 5 A(1); char z; };
struct t15 { int a : 3; int b : 5 A(2); int c : 20; char z; };
struct t16 { char a; char b : 3 A(2); char c : 6; char z; };
struct t17 { int a : 3; int : 0; int b : 5 A(8); };
struct t18 { int a : 3; long b : 40 A(4); char z; };
struct t19 { char a; int b : 12 A(1); char z; } __attribute__((packed));
struct t20 { char a; int b : 5 A(4) __attribute__((packed)); char z; };
struct t21 { char a; _Bool b : 1 A(4); char z; };
struct t22 { short a; int b : 17 A(2); char z; };
struct m1 { char a; short b A(4), c; char z; };
struct m2 { char a; short b : 4 A(4), c : 4; char z; };
struct m3 { char a; short b : 4, c : 4 A(4); char z; };
struct m4 { char a; short b, c A(8); char z; };
struct m5 { char a; A(4) short b : 4, c : 4; char z; };
struct m6 { char a; short A(4) b : 4, c : 4; char z; };
struct m7 { char a; short b : 4 A(4), c : 4 A(8), d : 2; char z; };
struct t23 { char a; int b : 5 A(8); int c : 7; long d; } g23 = { 1, -9, 33, 77 };
int main(void) {
	HEAD(struct t1); POS(struct t1, a); POS(struct t1, bf); POS(struct t1, z); printf("\n");
	HEAD(struct t2); POS(struct t2, a); POS(struct t2, b); POS(struct t2, bf); POS(struct t2, z); printf("\n");
	HEAD(struct t3); POS(struct t3, a); POS(struct t3, b); POS(struct t3, c); printf("\n");
	HEAD(struct t4); POS(struct t4, a); POS(struct t4, bf); POS(struct t4, z); printf("\n");
	HEAD(struct t5); POS(struct t5, a); POS(struct t5, bf); POS(struct t5, z); printf("\n");
	HEAD(struct t6); POS(struct t6, a); POS(struct t6, b); POS(struct t6, c); POS(struct t6, d); printf("\n");
	HEAD(struct t7); POS(struct t7, a); POS(struct t7, b); POS(struct t7, c); POS(struct t7, z); printf("\n");
	HEAD(struct t8); POS(struct t8, a); POS(struct t8, bf); POS(struct t8, z); printf("\n");
	HEAD(struct t9); POS(struct t9, a); POS(struct t9, bf); POS(struct t9, c); printf("\n");
	HEAD(struct t10); POS(struct t10, a); POS(struct t10, b); printf("\n");
	HEAD(union u1); POS(union u1, a); POS(union u1, bf); printf("\n");
	HEAD(struct t11); POS(struct t11, a); POS(struct t11, bf); POS(struct t11, g); printf("\n");
	HEAD(struct t12); POS(struct t12, a); POS(struct t12, b); POS(struct t12, z); printf("\n");
	HEAD(struct t13); POS(struct t13, a); POS(struct t13, b); POS(struct t13, z); printf("\n");
	HEAD(struct t14); POS(struct t14, a); POS(struct t14, b); POS(struct t14, z); printf("\n");
	HEAD(struct t15); POS(struct t15, a); POS(struct t15, b); POS(struct t15, c); POS(struct t15, z); printf("\n");
	HEAD(struct t16); POS(struct t16, a); POS(struct t16, b); POS(struct t16, c); POS(struct t16, z); printf("\n");
	HEAD(struct t17); POS(struct t17, a); POS(struct t17, b); printf("\n");
	HEAD(struct t18); POS(struct t18, a); POS(struct t18, b); POS(struct t18, z); printf("\n");
	HEAD(struct t19); POS(struct t19, a); POS(struct t19, b); POS(struct t19, z); printf("\n");
	HEAD(struct t20); POS(struct t20, a); POS(struct t20, b); POS(struct t20, z); printf("\n");
	HEAD(struct t21); POS(struct t21, a); POS(struct t21, b); POS(struct t21, z); printf("\n");
	HEAD(struct t22); POS(struct t22, a); POS(struct t22, b); POS(struct t22, z); printf("\n");
	HEAD(struct m1); POS(struct m1, a); POS(struct m1, b); POS(struct m1, c); POS(struct m1, z); printf("\n");
	HEAD(struct m2); POS(struct m2, a); POS(struct m2, b); POS(struct m2, c); POS(struct m2, z); printf("\n");
	HEAD(struct m3); POS(struct m3, a); POS(struct m3, b); POS(struct m3, c); POS(struct m3, z); printf("\n");
	HEAD(struct m4); POS(struct m4, a); POS(struct m4, b); POS(struct m4, c); POS(struct m4, z); printf("\n");
	HEAD(struct m5); POS(struct m5, a); POS(struct m5, b); POS(struct m5, c); POS(struct m5, z); printf("\n");
	HEAD(struct m6); POS(struct m6, a); POS(struct m6, b); POS(struct m6, c); POS(struct m6, z); printf("\n");
	HEAD(struct m7); POS(struct m7, a); POS(struct m7, b); POS(struct m7, c); POS(struct m7, d); POS(struct m7, z); printf("\n");
	struct t23 l23 = { 2, 11, -40, 5 }, *p = &g23;
	p->b += 3; p->c--; l23.b = l23.b * 2 - 30; l23.c ^= 5;
	printf("%d %d %d %ld %d %d %d %ld %d\n", g23.a, g23.b, g23.c, g23.d, l23.a, l23.b, l23.c, l23.d, (int)__builtin_offsetof(struct t23, d));
	return 0;
}
