/* __attribute__((aligned)) on a typedef gives the new name another alignment,
 * larger or smaller than the natural one; the size stays the same. */
#include <stdio.h>
#include <stddef.h>

typedef int i8 __attribute__((aligned(8)));
typedef __attribute__((aligned(16))) int i16;
typedef int i2 __attribute__((aligned(2)));
typedef char c4 __attribute__((aligned(4))), c1;
typedef int *p16 __attribute__((aligned(16)));
typedef int arr[3] __attribute__((aligned(16)));
typedef i8 i8b;
typedef const i8 ci8;
typedef i8 i8lo __attribute__((aligned(4)));
typedef int i32x __attribute__((aligned(8), aligned(32)));
typedef int i4x __attribute__((aligned(8)));
typedef int i4x;
typedef long l4 __attribute__((aligned(4)));
typedef struct { char c[16]; } S16 __attribute__((aligned(16)));

struct s { char c; i8 x; char d; };
typedef struct s s32 __attribute__((aligned(32)));
typedef struct s s16 __attribute__((aligned(16)));
typedef struct s s4 __attribute__((aligned(4)));
struct t { char c; i2 y; char d; i8b z; };
struct u { char c; s32 s; };
struct v { char c; s4 s; l4 l; };
struct a { char c; arr a; };
struct ar { char c; S16 a[2]; char d; };
struct ar2 { char c; i2 a[3]; char d; };
struct nest { char c; struct { i8 v; } n; union { i2 w; char z; } u; };
struct pk { char c; i8 x; } __attribute__((packed));
struct pk2 { char c; i8 x __attribute__((packed)); char d; };
struct pk3 { char c; i8 x __attribute__((aligned(2))); };
struct pk4 { char c; i2 x __attribute__((aligned(4))); };
struct bf { char c; i8 b : 3; i8 e : 30; char d; };
struct bf2 { char c; i2 b : 3; i2 e : 30; char d; };
struct bf3 { char c; i2 : 0; char d; i2 f : 7; };

char pad0 = 1; i8 g1 = 2; char pad1 = 3; i16 g2 = 4;
i8 *pp;

static int values(char a, i8 b, i2 c, s16 d) { return a + b * 10 + c * 100 + d.x * 1000; }

#define SHOW(T) printf(#T " %d %d\n", (int)sizeof(T), (int)_Alignof(T))
#define OFF(T, m) printf(#T "." #m " %d\n", (int)offsetof(T, m))

int main(void)
{
	typedef short sh __attribute__((aligned(16)));
	struct w { char c; sh s; };
	SHOW(i8); SHOW(i16); SHOW(i2); SHOW(c4); SHOW(c1); SHOW(p16); SHOW(arr);
	SHOW(i8b); SHOW(ci8); SHOW(i8lo); SHOW(i32x); SHOW(i4x); SHOW(l4); SHOW(S16);
	SHOW(i8 *); SHOW(S16[2]); SHOW(i2[3]); SHOW(sh); SHOW(struct w);
	SHOW(struct s); SHOW(s32); SHOW(s4); SHOW(struct t); SHOW(struct u); SHOW(struct v);
	SHOW(struct a); SHOW(struct ar); SHOW(struct ar2); SHOW(struct nest);
	SHOW(struct pk); SHOW(struct pk2); SHOW(struct pk3); SHOW(struct pk4);
	SHOW(struct bf); SHOW(struct bf2); SHOW(struct bf3);
	OFF(struct s, x); OFF(struct s, d); OFF(struct t, y); OFF(struct t, d); OFF(struct t, z);
	OFF(struct u, s); OFF(struct v, s); OFF(struct v, l); OFF(struct a, a); OFF(struct w, s);
	OFF(struct ar, a); OFF(struct ar2, a); OFF(struct pk, x); OFF(struct pk2, x);
	OFF(struct pk3, x); OFF(struct pk4, x); OFF(struct bf, d); OFF(struct bf2, d); OFF(struct bf3, d);
	printf("%d %d\n", (int)_Alignof(*pp), (int)_Alignof(((struct nest *)0)->n.v));
	{
		struct bf b = { 1, 2, 3, 4 };
		struct bf2 e = { 1, -2, -3, 4 };
		struct v o = { 1, { 2, 3, 4 }, 5 };
		s16 d = { 1, 7, 2 };
		s4 k = d;
		b.e = 0x1234567; e.b = 3; e.e--; e.c++;
		printf("%d %d %d %d\n", b.c, b.b, b.e, b.d);
		printf("%d %d %d %d\n", e.c, e.b, e.e, e.d);
		printf("%d %d %d %ld\n", o.c, o.s.x, o.s.d, o.l);
		printf("%d %d\n", values(1, 2, 3, k), pad0 + g1 + pad1 + g2);
	}
	{
		char x = 1; i8 l = 2; char y = 3; i16 m = 4;
		printf("%d %d %d %d\n", (int)((size_t)&l % 8), (int)((size_t)&m % 16),
			(int)((size_t)&g1 % 8), (int)((size_t)&g2 % 16));
		printf("%d\n", x + l + y + m);
	}
	return 0;
}
