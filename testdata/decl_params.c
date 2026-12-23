// Parameter declarators: named and unnamed, arrays, pointers to arrays,
// function pointers and functions.
int printf(const char *, ...);

struct ent { int v; struct ent *next; };
typedef unsigned gid;
typedef int row[4];

int sum_rows(int (*)[4], int);
int suspend(const struct ent *const [], int, const struct ent *);
int scan(const char *path, struct ent ***res, int (*sel)(const struct ent *), int (*cmp)(const struct ent **, const struct ent **));
int intscan(const char *, unsigned, int, unsigned long long);
int groups(unsigned long count, const gid list[]);
int run(char *const argv[], char *const *, const char *const *const names);
int nested(int (*)(int (*)(int), int), int);
int each(int f(int), int n);
int qualified(int n, const int a[static 2], int b[const], int c[static const 1], int *const d);
int sum2(int a[][3], int (*b)[3]);
int typed(row, row *);
int second(struct ent [2], char [], int [3][4]);
int unused(int (void), int (*[2])(void), void (*(*)(void))(int));

int suspend(const struct ent *const list[], int n, const struct ent *extra) {
	int s = extra->v;
	for (int i = 0; i < n; i++) s += list[i]->v;
	return s;
}

static struct ent *found[2];
int scan(const char *path, struct ent ***res, int (*sel)(const struct ent *), int (*cmp)(const struct ent **, const struct ent **)) {
	static struct ent a = {4, 0}, b = {9, &a};
	int n = 0;
	if (sel(&a)) found[n++] = &a;
	if (sel(&b)) found[n++] = &b;
	const struct ent *x = &a, *y = &b;
	*res = found;
	return path[0] == '.' ? n * 10 + cmp(&x, &y) : -1;
}
static int all(const struct ent *e) { return e->v > 0; }
static int cmp(const struct ent **a, const struct ent **b) { return (*b)->v - (*a)->v; }

int intscan(const char *s, unsigned base, int neg, unsigned long long lim) { return s[0] + base + neg + (lim >> 60); }
int groups(unsigned long count, const gid list[]) {
	int s = 0;
	while (count--) s = s * 10 + list[count];
	return s;
}
int run(char *const argv[], char *const *envp, const char *const *const names) {
	int n = 0;
	for (int i = 0; argv[i]; i++) n++;
	return printf("%s %s %s %d\n", argv[1], *envp, names[1], n);
}
static int twice(int x) { return 2 * x; }
static int apply(int (*f)(int), int x) { return f(x) + 1; }
int nested(int (*g)(int (*)(int), int), int x) { return g(twice, x); }
int each(int f(int), int n) { return f(n) + (*f)(n + 1); }
int qualified(int n, const int a[static 2], int b[const], int c[static const 1], int *const d) {
	*d = n; b[0]++;
	return a[1] + b[0] + c[0];
}

int main(void) {
	struct ent a = {1, 0}, b = {2, &a}, c = {3, &b};
	const struct ent *const list[] = {&a, &b};
	printf("%d\n", suspend(list, 2, &c));
	struct ent **res;
	int n = scan("./x", &res, all, cmp);
	printf("%d %d %d\n", n, res[0]->v, res[1]->next->v);
	printf("%d\n", intscan("A", 10, 1, -1ULL));
	gid g[3] = {1, 2, 3};
	printf("%d\n", groups(3, g));
	char *argv[] = {"zero", "one", 0}, *envp[] = {"env"};
	const char *names[] = {"n0", "n1"};
	run(argv, envp, names);
	printf("%d %d\n", nested(apply, 20), each(twice, 5));
	int p[2] = {10, 20}, q[1] = {30}, r = 0;
	int v = qualified(5, p, q, q, &r);
	printf("%d %d %d\n", v, q[0], r);
	return 0;
}
