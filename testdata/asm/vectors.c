#include <stdio.h>
#include <arm_neon.h>

/* Vectors as operands of asm statements: results, operands that are read and
   written, matching constraints, 8 and 16 bytes, elements by a modifier's
   arrangement, more than one at a time, and through a pointer. */

typedef int v4 __attribute__((vector_size(16)));
struct s { int a; uint64x2_t v; };

static void show(const char *name, const void *p, int n) {
	const unsigned char *b = p;
	printf("%s", name);
	for (int i = 0; i < n; i++) printf(" %02x", b[i]);
	printf("\n");
}

static uint64x2_t mlal(uint64x2_t acc, uint32x4_t l, uint32x4_t r) {
	__asm__("umlal   %0.2d, %1.2s, %2.2s" : "+w"(acc) : "w"(l), "w"(r));
	return acc;
}

int main(void) {
	uint32x4_t a = {1, 2, 3, 0xffffffff}, b = {5, 0xfffffffe, 7, 8};
	uint64x2_t acc = {10, 20};
	acc = mlal(acc, a, b);
	show("umlal", &acc, 16);

	v4 x = {1, -2, 3, -4}, y;
	__asm__("abs %0.4s, %1.4s" : "=w"(y) : "w"(x));
	show("abs", &y, 16);
	__asm__("add %0.4s, %0.4s, %2.4s" : "=w"(y) : "0"(y), "w"(x));
	show("tied", &y, 16);

	uint8x8_t d = vcreate_u8(0x0102030405060708), e;
	__asm__("rev64 %0.8b, %1.8b" : "=w"(e) : "w"(d));
	show("rev64", &e, 8);

	uint32x4x2_t z;
	__asm__("zip1 %0.4s, %2.4s, %3.4s\n\tzip2 %1.4s, %2.4s, %3.4s"
		: "=&w"(z.val[0]), "=&w"(z.val[1]) : "w"(a), "w"(b));
	show("zip", &z, 32);

	struct s t = {7, {1, 2}}, *p = &t;
	unsigned long n = 40;
	__asm__("dup v0.2d, %x1\n\tadd %0.2d, %0.2d, v0.2d" : "+w"(p->v) : "r"(n) : "v0");
	show("member", &p->v, 16);

	float32x2_t f = {1.5f, 2.5f};
	float s;
	__asm__("faddp %s0, %1.2s" : "=w"(s) : "w"(f));
	printf("faddp %g\n", s);
	__asm__("" : "+w"(f));
	show("guard", &f, 8);
	return 0;
}
