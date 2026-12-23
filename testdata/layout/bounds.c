/* sizeof, _Alignof and offsetof in the constant expressions of declarations. */
#include <stddef.h>
int printf(const char *, ...);
struct pt { char tag; int x, y; };
typedef char name_t[12];
typedef long pair_t[2];
char buf[37];
struct pt pts[4];
struct holder { int check[1]; char name[9]; struct pt in[3]; pair_t two; };
char a1[sizeof buf], a2[sizeof pts], a3[sizeof(struct holder)], a4[sizeof pts[0]];
char a5[sizeof(struct { int check[1]; })], a6[sizeof(((struct holder *)0)->name)], a7[sizeof(name_t)];
char a8[offsetof(struct holder, in)], a9[offsetof(struct pt, y) + 1], a10[_Alignof(struct holder)];
char a11[sizeof pts / sizeof *pts], a12[sizeof(pair_t) + sizeof(int[3])], a13[sizeof "four"];
char a14[-sizeof(_Bool) + 5], a15[(sizeof(short) == 2) ? 3 : 7];
struct user { char pad[64 - sizeof(struct pt)]; union { struct pt p; char raw[2 * sizeof(struct pt)]; } u;
	unsigned w : sizeof(int) * 4; };
enum { E1 = sizeof(struct user), E2 = offsetof(struct user, u), E3 = sizeof(name_t) * 2 };
_Static_assert(sizeof(struct pt) == 12, "pt");
_Static_assert(sizeof(struct holder) == 72 && offsetof(struct holder, two) == 56, "holder");
int inferred[] = {1, 2, 3, 4, 5};
char a16[sizeof inferred];

int param(char s[20], int g[3][4], pair_t p)
{
	char here[sizeof s + sizeof g[0] + sizeof p];
	return sizeof here;
}

int main(void)
{
	short loc[5];
	struct pt one;
	char b1[sizeof loc], b2[sizeof one], b3[sizeof one.tag + sizeof one.x];
	typedef struct { char c; short s; } tiny;
	char b4[sizeof(tiny)], b5[sizeof(tiny[5])];
	int n = 6;
	struct pt vla[n];
	short v2[n][3];
	printf("%d %d %d %d %d\n", (int)sizeof a1, (int)sizeof a2, (int)sizeof a3, (int)sizeof a4, (int)sizeof a5);
	printf("%d %d %d %d %d\n", (int)sizeof a6, (int)sizeof a7, (int)sizeof a8, (int)sizeof a9, (int)sizeof a10);
	printf("%d %d %d %d %d %d\n", (int)sizeof a11, (int)sizeof a12, (int)sizeof a13, (int)sizeof a14, (int)sizeof a15, (int)sizeof a16);
	printf("%d %d %d\n", E1, E2, E3);
	printf("%d\n", param(a1, 0, 0));
	printf("%d %d %d %d %d\n", (int)sizeof b1, (int)sizeof b2, (int)sizeof b3, (int)sizeof b4, (int)sizeof b5);
	printf("%d %d %d\n", (int)sizeof vla, (int)sizeof v2, (int)sizeof v2[0]);
	printf("%d %d\n", (int)((char *)&vla[2] - (char *)vla), (int)((char *)&v2[2][1] - (char *)v2));
	return 0;
}
