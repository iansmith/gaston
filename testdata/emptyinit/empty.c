/* Arrays whose bound comes from an empty initializer have no elements, as
   arrays declared with [0] have (GNU C, and C23 for "= {}"). */
int printf(const char *, ...);

int g_empty[] = {};
int g_zero[0];
int g_zero_init[0] = {};
char g_chars[] = {};
double g_rows[][3] = {};
int g_one[] = {7};
int after = 99;

struct pair { int a, b; };
struct pair g_pairs[] = {};
struct none {};
struct none g_nones[] = {{}, {}};
struct tail { int n; int rest[]; };
struct tail g_tail = {3, {}};
static struct { int a, b, c; int d[]; } g_ss[] = {{1, 2, 3, {}}};

#define N(a) ((int)(sizeof(a) / sizeof(a)[0]))

static int sum(int *p, int n)
{
	int s = 0;
	for (int i = 0; i < n; i++)
		s += p[i];
	return s;
}

/* The type of an array without a bound, taken with typeof: its initializer
   tells the bound here too. */
int (*unbound)[];
__typeof__(*unbound) t_empty = {};
__typeof__(*unbound) t_two = {1, 2};
_Static_assert(sizeof t_empty == 0 && sizeof t_two == 2 * sizeof(int), "");

int main(void)
{
	int before = 11;
	int empty[] = {};
	int zero[0];
	int zero_init[0] = {};
	char chars[] = {};
	double rows[][3] = {};
	struct pair pairs[] = {};
	int one[] = {5};
	int two[] = {5, 6};
	int behind = 22;
	static int s_empty[] = {};
	static long s_one[] = {1};

	printf("globals: %d %d %d %d %d %d %d %d %d %d\n", (int)sizeof g_empty, (int)sizeof g_zero,
		(int)sizeof g_zero_init, (int)sizeof g_chars, (int)sizeof g_rows, (int)sizeof g_one,
		(int)sizeof g_pairs, (int)sizeof g_nones, (int)sizeof g_tail, (int)sizeof g_ss);
	printf("locals: %d %d %d %d %d %d %d %d %d %d\n", (int)sizeof empty, (int)sizeof zero,
		(int)sizeof zero_init, (int)sizeof chars, (int)sizeof rows, (int)sizeof pairs,
		(int)sizeof one, (int)sizeof two, (int)sizeof s_empty, (int)sizeof s_one);
	printf("literals: %d %d %d\n", (int)sizeof(int[]){}, (int)sizeof(int[]){1, 2, 3},
		(int)sizeof(struct pair[]){});
	printf("rows: %d %d\n", (int)sizeof g_rows[0], (int)sizeof rows[0]);
	printf("sums: %d %d %d %d\n", sum(empty, N(empty)), sum(g_empty, 0), sum(one, N(one)), sum(two, N(two)));
	printf("typeof: %d %d\n", (int)sizeof(__typeof__(empty)), (int)sizeof(__typeof__(g_one)));
	__typeof__(*unbound) t_local = {}, t_three = {1, 2, 3};
	static __typeof__(*unbound) t_static = {4};
	printf("typeof without a bound: %d %d %d %d %d %d %d\n", (int)sizeof t_empty, (int)sizeof t_two,
		(int)sizeof t_local, (int)sizeof t_three, (int)sizeof t_static,
		(int)sizeof(__typeof__(*unbound)){}, (int)sizeof(__typeof__(*unbound)){5, 6});
	printf("its sums: %d %d %d\n", sum(t_two, N(t_two)), sum(t_three, N(t_three)), sum(t_static, N(t_static)));
	/* The neighbours of the empty arrays keep their values. */
	printf("around: %d %d %d %d %d\n", before, behind, after, g_tail.n, g_ss[0].c);
	return 0;
}
