#include <stdio.h>
#include <stddef.h>
#include <stdint.h>

/* The argument of __attribute__((aligned())) is any integer constant
   expression. */

#define MOD(p, n) ((int)((uintptr_t)(p) % (n)))
#define A(...) __attribute__((aligned(__VA_ARGS__)))

enum { E = 32 };
typedef struct { long a, b; } pair;

char c0;
char a A(sizeof(long));
char c1;
char b A(1 << 6);
char c2, c A(E), d A(E / 2);
char e A(__alignof__(double)), f A(offsetof(pair, b)), g A('@');
char h A(sizeof(pair) > 8 ? 16 : 8), i A((char)8), j A((pair *)0 == 0 ? 8 : 1);
__attribute__((unused, aligned(
	sizeof(int) *	/* on lines */
	4), used)) char k;

struct member { char c; char x A(sizeof(pair)); char y A(2 * sizeof(int)); char z; };
struct A(E) front { char c; };
struct back { char c; } __attribute__((packed, aligned(sizeof(short))));
struct both { char c; long l; } __attribute__((packed)) A(1 << 2);
typedef char wide A(sizeof(struct { long a, b, c, d; }));
struct holder { char c; wide w; };
union A(sizeof(pair)) onion { char c; };

static int local(int n)
{
	enum { E = 16 };
	typedef int pair;	/* hides the type */
	char pad = 1;
	char x A(E) = 2;
	char y A(sizeof(pair) * 2) = 3;
	static char s A(sizeof(pair) * 16) = 4;
	struct { char c; char d A(sizeof n * 2); } t = { 5, 6 };
	return MOD(&x, 16) + MOD(&y, 8) + MOD(&s, 64) + (int)offsetof(__typeof__(t), d) * 100
		+ pad + x + y + s + t.c + t.d + n;
}

int main(void)
{
	printf("%d %d %d %d\n", MOD(&a, 8), MOD(&b, 64), MOD(&c, 32), MOD(&d, 16));
	printf("%d %d %d %d %d %d\n", MOD(&e, 8), MOD(&f, 8), MOD(&g, 64), MOD(&h, 16), MOD(&i, 8), MOD(&j, 8));
	printf("%d %d\n", MOD(&k, 16), c0 + c1 + c2);
	printf("%d %d %d %d %d\n", (int)offsetof(struct member, x), (int)offsetof(struct member, y),
		(int)offsetof(struct member, z), (int)sizeof(struct member), (int)_Alignof(struct member));
	printf("%d %d %d\n", (int)sizeof(struct front), (int)sizeof(struct back), (int)sizeof(struct both));
	printf("%d %d %d\n", (int)_Alignof(wide), (int)sizeof(struct holder), (int)sizeof(union onion));
	printf("%d %d\n", local(7), (int)sizeof(pair));
	return 0;
}
