/* Binary constants, which GNU C has and ISO C has from C23 on: their values,
   their types, their suffixes, in #if, in a macro and as a string. */
#include <stdio.h>

#define MASK 0b1111
#define BIT(n) (0b1 << (n))
#define STR(x) #x
#define TYPE(x) _Generic((x), int: "int", unsigned: "unsigned", long: "long", \
	unsigned long: "unsigned long", long long: "long long", \
	unsigned long long: "unsigned long long")

enum { K = 0b111, L = 0B1000 };
static int table[0b11] = { 0b1, 0b10, 0b11 };

#if 0b101 == 5 && 0B11 + 0b1 == 4 && 0b11111111111111111111111111111111 == 0xffffffff
#define IN_IF 1
#else
#define IN_IF 0
#endif

#if 0b1111111111111111111111111111111111111111111111111111111111111111 > 0 && -0b1 < 0
#define SIGNS 1
#else
#define SIGNS 0
#endif

int main(void) {
	printf("%d %d %d %d\n", 0b0, 0b1, 0b101, 0B11111111);
	printf("%d %d %d\n", K, L, (int)(sizeof table / sizeof table[0]));
	printf("%d %d %d\n", table[0], table[1], table[2]);
	printf("%d %d %d %d\n", MASK, BIT(4), IN_IF, SIGNS);
	printf("%s\n", STR(0b11));
	printf("%s, %s, %s\n", TYPE(0b1), TYPE(0b1u), TYPE(0b1L));
	printf("%s, %s, %s\n", TYPE(0b1ul), TYPE(0b1ll), TYPE(0B1LLU));
	/* like a hexadecimal constant, one that an int does not hold is unsigned */
	printf("%s, %s, %s\n", TYPE(0b1111111111111111111111111111111),
		TYPE(0b11111111111111111111111111111111),
		TYPE(0b111111111111111111111111111111111));
	printf("%s\n", TYPE(0b1111111111111111111111111111111111111111111111111111111111111111));
	printf("%lu %lx\n", 0b1111111111111111111111111111111111111111111111111111111111111111,
		0b1010UL << 60);
	switch (5) {
	case 0b101:
		printf("case\n");
	}
	printf("%d\n", 0b10 - 0b1 + -0b11);
	return 0b101010;
}
