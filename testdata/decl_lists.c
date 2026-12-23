// Declarator lists: qualifiers, functions, function pointers, arrays and
// nested parentheses, each with its own type.
int printf(const char *, ...);

static int count;
static void bump(void) { count++; }
static void bump10(void) { count += 10; }

extern void (*const start)(void), (*const end)(void);
void (*const start)(void) = bump, (*const end)(void) = bump10;

long first(), second(int), *third(void);
long first() { return 1; }
long second(int x) { return 2 + x; }
static long cell = 33;
long *third(void) { return &cell; }

typedef int binop(int, int);
binop add, sub, *chosen;
int add(int a, int b) { return a + b; }
int sub(int a, int b) { return a - b; }
extern binop *const ops[2], **opsp;
binop *const ops[2] = {add, sub}, **opsp = (binop **)ops;

static int (*pick(int which))(int, int) { return which ? sub : add; }
static int (*(*picker)(int))(int, int) = pick;
int (paren)(int x) { return x * 3; }
int ((nested_paren)) = 8;
char *(*(*rows)[2])(void);

struct args { char *const *argv, *const *envp; int n; };

int main(void) {
	start(); end(); (*end)();
	printf("%d\n", count);
	printf("%ld %ld %ld\n", first(), second(5), *third());
	chosen = sub;
	printf("%d %d %d %d\n", add(1, 2), chosen(9, 4), ops[0](5, 6), opsp[1](5, 6));
	printf("%d %d %d\n", pick(1)(7, 3), picker(0)(7, 3), (*picker)(1)(8, 3));
	printf("%d %d\n", paren(4), nested_paren);

	int a = 1, *p = &a, **pp = &p, arr[3] = {1, 2, 3}, (*fp)(int, int) = add, (q) = 5;
	char *words[] = {"w0", "w1"}, *const *w = words, c = 'c', **ww = words;
	printf("%d %d %d %d %d %d\n", a, *p, **pp, arr[2], fp(a, arr[1]), q);
	printf("%s %s %c %s\n", w[1], *w, c, *ww);

	struct args x = {words, w, 2};
	printf("%s %s %d\n", x.argv[0], x.envp[1], x.n);

	// Bounds may use the declarators before them.
	enum { N = 3 } e = N;
	long l1, *l2[sizeof l1 / 4], *l3[N + sizeof l2 / sizeof *l2];
	printf("%d %d %d\n", (int)sizeof l2, (int)sizeof l3, e);

	// Function types in casts and sizeof.
	void *a0 = (void *)bump;
	(*(void (*)(void))a0)();
	void (*slot)(void) = bump10;
	void *sp = &slot;
	(*(void (**)(void))sp)();
	(**(void (**)(void))sp)();
	printf("%d %d %d\n", count, (int)sizeof(void (*)()), (int)sizeof(int *(*[3])(int)));

	int local(int), other(void);
	printf("%d %d\n", local(3), other());
	return 0;
}
int local(int x) { return x + 100; }
int other(void) { return 200; }
