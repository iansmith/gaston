// Attributes in brackets in the places that only they have: what they are
// for is the type or the name next to them (stdattr.go).
#include <stdio.h>
struct s { char c; int i; } [[gnu::aligned(16)]] x;
typedef struct { char c; int i; } [[gnu::aligned(16)]] t;
struct [[gnu::aligned(16)]] fwd; struct fwd { char c; int i; };
struct [[gnu::packed]] fwp; struct fwp { char c; int i; };
int * [[gnu::aligned(16)]] const pc = 0;
int [[gnu::aligned(16)]] *pi;
int [[gnu::mode(DI)]] *pm;
int ar[3] [[gnu::aligned(32)]];
struct m { char c; int [[gnu::aligned(16)]] i; char d; int j [[gnu::aligned(8)]]; char e; [[gnu::aligned(16)]] char f; };
struct b { char c; int b [[gnu::packed]] : 3; long d [[gnu::mode(SI)]] : 20; };
enum [[gnu::packed]] e { A, B };
t tv;
int main(void) {
	printf("x %zu %zu s %zu %zu\n", sizeof x, __alignof__(x), sizeof(struct s), _Alignof(struct s));
	printf("t %zu %zu tv %zu %zu\n", sizeof(t), _Alignof(t), sizeof tv, __alignof__(tv));
	printf("fwd %zu %zu fwp %zu %zu\n", sizeof(struct fwd), _Alignof(struct fwd), sizeof(struct fwp), _Alignof(struct fwp));
	printf("pc %zu pi %zu *pi %zu %zu pm %zu ar %zu %zu\n", __alignof__(pc), __alignof__(pi), __alignof__(*pi), sizeof *pi, sizeof *pm, sizeof ar, __alignof__(ar));
	printf("m %zu %zu b %zu %zu e %zu\n", sizeof(struct m), _Alignof(struct m), sizeof(struct b), _Alignof(struct b), sizeof(enum e));
	printf("%zu %zu %zu %zu\n", sizeof(int [[gnu::aligned(16)]]), _Alignof(int [[gnu::aligned(16)]]), sizeof(int [3] [[gnu::aligned(16)]]), _Alignof(int [3] [[gnu::aligned(16)]]));
	printf("%d %d %d\n", (int)((unsigned long)&x % 16), (int)((unsigned long)&tv % 16), (int)((unsigned long)&ar % 32));
	return 0;
}
