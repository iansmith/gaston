// __builtin_clear_padding: every bit that holds no value is cleared and no
// other. Each object is filled with ones first; what is left is printed.
int printf(const char *, ...);
void *memset(void *, int, unsigned long);

struct S { char a; long b; };
struct M { char a; short b; char c; int d; char e; };
struct B1 { int a : 3; int : 5; int b : 7; unsigned c : 1; char d; };
struct B2 { long a : 40; char b; };
struct B3 { char a; int b : 4; };
struct B4 { int a : 5; int : 0; int b : 5; short c; };
struct B5 { unsigned a : 1; unsigned long b : 33; unsigned c : 9; };
struct __attribute__((packed)) P1 { char a; long b; short c; int d : 3; int e : 11; };
struct P2 { char a; long b __attribute__((packed)); int c; };
struct P3 { char a; int b __attribute__((aligned(8))); char c; } __attribute__((packed));
#pragma pack(push, 2)
struct P4 { char a; long b; char c; int d : 3; };
#pragma pack(pop)
union U1 { char a; int b; };
union U2 { struct S s; char c[3]; };
union U3 { char a; short b; struct { char x; int y; } t; };
union U4 { int a : 5; int b : 12; };
union U5 { struct S a[3]; long l; };
union U6 { struct { char a; short b; } x; struct { short a; char b; } y; };
union U7 { char c[5]; int i; };
// A bit-field that is a member of a union counts with whole bytes in gcc;
// inside a structure in the union it counts with its bits.
union BA { int a : 5; };
union BC { int a : 5; int b : 12; };
union BD { struct { int a : 5; } s; struct { int b : 12; } t; };
union BF { int a : 3; char c; };
union BG { long a : 33; int b : 9; short s; };
union BH { struct { int : 3; int a : 2; } s; };
union BI { struct { int : 3; int a : 2; } s; int b : 1; };
union BK { int : 4; int a : 9; };
union BL { struct { char c; int a : 9; } s; int b : 3; };
struct BM { union BC c; char d; };
union BN { unsigned a : 1; unsigned b : 31; };
union BO { unsigned a : 17; };
struct N1 { char c; struct S a[3]; char d; };
struct N2 { char c; struct S a[10]; };
struct N3 { char c; union U3 u; struct M m[2][3]; };
struct A1 { char c; _Alignas(64) char d; };
struct A2 { char c; _Alignas(1024) char d; char e; };
struct L1 { char c; long double d; char e; };
struct L2 { char c; __int128 d; _Bool e; };
struct L3 { char c; _Complex float f; char d; _Complex double g; };
struct An { char a; struct { char b; int c; }; union { short d; char e; }; long f; };
struct Z { struct S c[0]; char d; };
struct E { };
struct W { char a; struct E e; int b; };
enum Color { RED, GREEN };
struct En { _Bool b; enum Color c; char d; void *p; char e; void (*f)(void); };
struct Big { char a; int b[1000]; char c; long d; };
struct V { char a; double b; };

static void dump(const char *what, void *p, unsigned long n) {
	unsigned char *b = p;
	printf("%s:", what);
	if (n > 96) {
		// Too long to print: where the zero bytes are, and a sum.
		unsigned long sum = 0, zeros = 0;
		for (unsigned long i = 0; i < n; i++) sum = sum * 31 + b[i], zeros += b[i] == 0;
		printf(" %lu bytes, %lu zero, sum %lx", n, zeros, sum);
	} else
		for (unsigned long i = 0; i < n; i++) printf("%s%02x", i % 8 ? "" : " ", b[i]);
	printf("\n");
}

#define T(type) do { type x; memset(&x, 0xff, sizeof x); __builtin_clear_padding(&x); dump(#type, &x, sizeof x); } while (0)

static void vla(int n, int m) {
	struct V a[n];
	memset(a, 0xff, sizeof a);
	__builtin_clear_padding(&a);
	dump("V[n]", a, sizeof a);
	struct M b[n][3];
	memset(b, 0xff, sizeof b);
	__builtin_clear_padding(&b);
	dump("M[n][3]", b, sizeof b);
	memset(b, 0xff, sizeof b);
	__builtin_clear_padding(b); // the first row only
	dump("M[n][3], a row", b, sizeof b);
	struct B1 c[n][m];
	memset(c, 0xff, sizeof c);
	__builtin_clear_padding(&c);
	dump("B1[n][m]", c, sizeof c);
	memset(c, 0xff, sizeof c);
	__builtin_clear_padding(c + 1); // the second row
	dump("B1[n][m], a row", c, sizeof c);
	struct V (*p)[n] = &a;
	memset(a, 0xff, sizeof a);
	__builtin_clear_padding(p);
	dump("V(*)[n]", a, sizeof a);
	struct S z[n][0];
	__builtin_clear_padding(z);
	__builtin_clear_padding(&z);
	int plain[n];
	memset(plain, 0xff, sizeof plain);
	__builtin_clear_padding(&plain);
	dump("int[n]", plain, sizeof plain);
}

static struct S global[3];
static int calls;
static struct S *next(void) { calls++; return &global[1]; }

int main(void) {
	T(struct S); T(struct M); T(struct B1); T(struct B2); T(struct B3); T(struct B4); T(struct B5);
	T(struct P1); T(struct P2); T(struct P3); T(struct P4);
	T(union U1); T(union U2); T(union U3); T(union U4); T(union U5); T(union U6); T(union U7);
	T(union BA); T(union BC); T(union BD); T(union BF); T(union BG); T(union BH); T(union BI); T(union BK);
	T(union BL); T(struct BM); T(union BN); T(union BO);
	T(struct N1); T(struct N2); T(struct N3); T(struct A1); T(struct A2);
	T(struct L1); T(struct L2); T(struct L3); T(struct An); T(struct Z); T(struct W); T(struct En);
	T(struct Big);
	T(int); T(long double); T(_Bool); T(void *); T(double); T(_Complex double); T(enum Color);
	typedef struct S S4[4]; typedef struct S S20[20]; typedef struct M M35[3][5]; typedef union U3 U9[9];
	typedef struct S Z0[0]; typedef int I100[100]; typedef struct B1 B300[300];
	T(S4); T(S20); T(M35); T(U9); T(I100); T(B300);
	struct E e; __builtin_clear_padding(&e);
	Z0 z; __builtin_clear_padding(&z); __builtin_clear_padding(z);
	vla(5, 3); vla(1, 1); vla(0, 4);

	// The object is the one pointed to: one element, a member.
	memset(global, 0xff, sizeof global);
	__builtin_clear_padding(next());
	dump("one element", global, sizeof global);
	memset(global, 0xff, sizeof global);
	__builtin_clear_padding(global); // an array is a pointer to its first element
	dump("the first", global, sizeof global);
	memset(global, 0xff, sizeof global);
	__builtin_clear_padding(&global);
	dump("the array", global, sizeof global);
	struct N1 n1; memset(&n1, 0xff, sizeof n1);
	__builtin_clear_padding(&n1.a[2]);
	dump("a member", &n1, sizeof n1);
	memset(&n1, 0xff, sizeof n1);
	__builtin_clear_padding(&n1.a);
	dump("an array member", &n1, sizeof n1);
	volatile struct S vs; memset((void *)&vs, 0xff, sizeof vs);
	__builtin_clear_padding(&vs);
	dump("volatile", (void *)&vs, sizeof vs);
	__builtin_clear_padding(main);
	__builtin_clear_padding(&main);
	printf("calls %d\n", calls);
	return 0;
}
