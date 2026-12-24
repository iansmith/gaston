/* Arrays of pointers to a function type that typeof names. */
int printf(const char *, ...);
int one(int x) { return x + 1; }
int twice(int x) { return 2 * x; }

__typeof__(one) *table[2] = {one, twice};
__typeof__(one) *grid[2][2] = {{one, twice}, {twice}};
__typeof__(one) **indirect[1] = {&table[1]};
typedef __typeof__(one) *T[2];
T typed = {twice, one};
extern __typeof__(one) *open[];
__typeof__(one) *open[] = {one, one, twice};
struct s {
	__typeof__(one) *m[2];
} sv = {{twice, one}};

static int pick(__typeof__(one) *a[2], int i) { return a[i](10); }

int main(void) {
	__typeof__(one) *local[] = {twice, twice, one};
	printf("%d %d %d %d %d\n", table[0](1), table[1](1), grid[0][1](3), grid[1][0](4), grid[1][1] == 0);
	printf("%d %d %d %d\n", (*indirect[0])(5), typed[0](6), typed[1](6), (int)(sizeof open / sizeof open[0]));
	printf("%d %d %d %d\n", sv.m[0](7), pick(table, 0), pick(local, 2), (int)(sizeof local / sizeof local[0]));
	return 0;
}
