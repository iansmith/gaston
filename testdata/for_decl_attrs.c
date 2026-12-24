/* The declaration in a for statement takes attributes like any other: after
   a declarator for that one, among the specifiers for all of them. The
   commas of the header's expressions do not count as declarators for the
   declarations that follow the statement. */
int printf(const char *, ...);
#define ALIGNED(p, n) (((unsigned long)(p) & ((n) - 1)) == 0)

int main(void)
{
	int n = 0, i, j;
	for (int a __attribute__((aligned(16))) = 0, b = 2; a < b; a++, n++)
		printf("after a declarator: %d %d, %d %d\n", (int)_Alignof(a), ALIGNED(&a, 16), (int)_Alignof(b), b);
	for (__attribute__((aligned(32))) char c = 'x', d = 'y'; n < 3; n++)
		printf("specifiers: %d %d, %d %d, %c%c\n", (int)_Alignof(c), ALIGNED(&c, 32), (int)_Alignof(d), ALIGNED(&d, 32), c, d);
	for (int a = 0, b __attribute__((aligned(8), unused)) = 1; a < b; a++)
		printf("second declarator: %d %d %d\n", (int)_Alignof(a), (int)_Alignof(b), ALIGNED(&b, 8));
	for (int a __attribute__((unused)) = (1, 2), b __attribute__((aligned(16))) = (3); a < b; a++)
		printf("parentheses: %d %d %d\n", (int)_Alignof(a), (int)_Alignof(b), a + b);
	for (struct { char c; int m __attribute__((aligned(8))); } s = { 1, 2 }; s.c; s.c = 0)
		printf("member: %d %d\n", (int)sizeof s, s.c + s.m);
	for (struct { char c; int m; } __attribute__((packed)) s = { 1, 2 }; s.c; s.c = 0)
		printf("packed: %d %d\n", (int)sizeof s, s.c + s.m);
	for (int a __attribute__((mode(DI))) = 1L << 40; a; a = 0)
		printf("mode: %d %ld\n", (int)sizeof a, a);
	for (i = 0, j = 1; i < j; i++, j--)
		for (int a = 0, b __attribute__((aligned(8))) = 1; a < b; a++, b--)
			printf("nested: %d %d\n", (int)_Alignof(a), (int)_Alignof(b));
	int x __attribute__((aligned(16))), y;
	for (;; i++, j++) {
		int p __attribute__((aligned(16))), q;
		printf("in the body: %d %d\n", (int)_Alignof(p), (int)_Alignof(q));
		break;
	}
	int z, w __attribute__((aligned(16)));
	printf("after the statement: %d %d %d %d\n", (int)_Alignof(x), (int)_Alignof(y), (int)_Alignof(z), (int)_Alignof(w));
	return 0;
}
