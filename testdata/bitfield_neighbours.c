/* Stores into bit-fields whose containers reach into other members: each store
   leaves the others as they are, and the bytes are those that gcc has. That
   the others are not written at all, which a second thread could see, is for
   TestBitFieldStoreUnits. */
int printf(const char *, ...);
void *memset(void *, int, unsigned long);

struct A { unsigned a : 5; char c; };
struct B { char c; unsigned a : 7; unsigned b : 12; };
struct C { unsigned long a : 20; short s; };
struct D { unsigned a : 16; short s; };
struct E { unsigned long a : 33; int b : 6; char c; };
struct F { unsigned a : 5; char : 0; unsigned b : 3; char c; };
struct G { short s; int a : 9; int b : 7; };
struct H { char c; unsigned long a : 40; int : 3; int b : 10; char d[]; };
struct I { struct { char c; int a : 9; char d; }; int b : 3; unsigned char e; };
struct J { char c; unsigned long a : 56; };

#define CHECK(S, f, v) do { \
	struct S s; \
	for (int fill = 0; fill < 256; fill += 85) { \
		memset(&s, fill, sizeof s); \
		int r = (s.f = (v)) == s.f; \
		s.f += 3; s.f ^= 5; s.f--; \
		printf(" %d:", r); \
		for (unsigned i = 0; i < sizeof s; i++) \
			printf("%02x", ((unsigned char *)&s)[i]); \
	} \
	printf(" %s.%s\n", #S, #f); \
} while (0)

int main(void)
{
	CHECK(A, a, 21);
	CHECK(B, a, 0x55);
	CHECK(B, b, 0xabc);
	CHECK(C, a, 0xabcde);
	CHECK(D, a, 0xbeef);
	CHECK(E, a, 0x123456789);
	CHECK(E, b, -7);
	CHECK(F, a, 9);
	CHECK(F, b, 6);
	CHECK(G, a, -200);
	CHECK(G, b, 63);
	CHECK(H, a, 0xfedcba9876);
	CHECK(H, b, -500);
	CHECK(I, a, 200);
	CHECK(I, b, -3);
	CHECK(J, a, 0xfedcba98765432);
	return 0;
}
