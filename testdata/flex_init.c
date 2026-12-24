#include <stdio.h>
struct s { int n; int a[]; };
struct c { char k; char a[]; };
static struct s g = { 2, { 10, 20 } };
struct s h = { 3, 1, 2, 3 };
struct c str = { 'x', "flex" };
struct s des = { .a[2] = 7, .n = 3 };
struct s *lit = &(struct s){ 2, { 5, 6 } };
struct s none = { 4 };
int after = 99;
int sum(struct s *p) { int t = 0; for (int i = 0; i < p->n; i++) t += p->a[i]; return t; }
int main(void) {
	static struct s loc = { 4, { 1, 2, 3, 4 } };
	struct s plain = { 7 };
	printf("%d %d %d %d %d\n", sum(&g), sum(&h), sum(&des), sum(lit), sum(&loc));
	printf("%s %c %d %d %d\n", str.a, str.k, none.n, plain.n, after);
	printf("%zu %zu\n", sizeof g, sizeof str);
	return 0;
}
