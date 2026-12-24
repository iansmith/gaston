// An array of no elements, an extension of gcc: "T a[0]" with or without an
// initializer, and "T a[] = {}", whose initializer tells the bound 0. Its
// size is 0, and a table that a macro leaves empty has no entry to visit.
#include <stdio.h>

struct e { int k; const char *n; };
#define ENTRIES
static const struct e table[] = { ENTRIES };
_Static_assert(sizeof table == 0, "table");
enum { entries = sizeof table / sizeof table[0] };

int z0[0];
int z1[0] = {};
int z2[] = {};
_Static_assert(sizeof z1 == 0 && sizeof z2 == 0, "z1, z2");
char after2[sizeof z2 + 2];
typedef int Z[0];
Z z3 = {};
typedef int U[];
U u0 = {};
U u2 = {1, 2};
__typeof__(int[0]) t0 = {};
__typeof__(int[]) t3 = {1, 2, 3};
struct e se[] = {};
char s0[] = {};
char s1[0] = "";
char s2[] = "";
int m0[][2] = {};
int m1[0][2] = {};
int m2[2][0] = {};
int m3[2][0] = {{}, {}};
int m4[][0] = {{}, {}, {}};
int c0[] = (int[]){};
static int after = 7;

// The bound of an earlier declaration stays.
extern int e5[5];
int e5[] = {};
extern int e0[];
int e0[] = {};

struct h { int n; int t[0]; };
struct h h1 = {1, {}};
struct h2 { int n; int t[0]; int m; };
struct h2 h2 = {1, {}, 2};

int main(void) {
	int l0[0];
	int l1[] = {};
	int l2[0] = {};
	int guard = 5;
	static int sl[] = {};
	static struct e st[0] = {};
	printf("%zu %zu %zu %zu %d\n", sizeof table, sizeof z0, sizeof z1, sizeof z2, (int)entries);
	printf("%zu %zu %zu %zu %zu %zu\n", sizeof after2, sizeof z3, sizeof u0, sizeof u2, sizeof t0, sizeof t3);
	printf("%zu %zu %zu %zu\n", sizeof se, sizeof s0, sizeof s1, sizeof s2);
	printf("%zu %zu %zu %zu %zu %zu\n", sizeof m0, sizeof m1, sizeof m2, sizeof m3, sizeof m4, sizeof c0);
	printf("%zu %zu %zu %zu %zu\n", sizeof l0, sizeof l1, sizeof l2, sizeof sl, sizeof st);
	printf("%zu %zu %zu %zu\n", sizeof(int[]){}, sizeof(int[0]){}, sizeof(struct e[]){}, sizeof(struct h));
	printf("%zu %zu %d %d %d\n", sizeof e5, sizeof e0, h1.n, h2.n, h2.m);
	int n = 0;
	for (unsigned i = 0; i < sizeof table / sizeof table[0]; i++)
		n++;
	for (int *p = l1; p < l1 + sizeof l1 / sizeof l1[0]; p++)
		n++;
	printf("%d %d %d %d\n", n, after, guard, u2[1] + t3[2]);
	return 0;
}
