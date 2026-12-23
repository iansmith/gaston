/* Declarations without a type specifier: the type is int (C90 6.5.2). */
#include <stdio.h>

static counter;
const limit = 3;
volatile flag;
extern shared;
shared = 40;
bare;
table[] = {1, 2, 3, 4};
*ptr = &shared;
(*op)();
unsigned u = -1;
typedef word;
word w = 7;
struct s { const c; volatile *p; unsigned b : 3; };

static twice(x) { return 2 * x; }
add(a, b) { return a + b; }
*where() { return &shared; }
extern later();
inline static quick(void) { return 5; }
max(a, b) long b; { return a > b ? a : (int)b; }
const answer(void) { return 42; }

main(argc, argv) char **argv;
{
	register i;
	auto j;
	static calls;
	const k = 10;
	volatile v = 1;
	struct s st = {6, &shared, 5};

	op = add;
	j = 0;
	for (i = 0; i < limit; i++)
		j += twice(i);
	calls++;
	counter += calls;
	bare = sizeof bare + sizeof(const) + sizeof(volatile *);
	printf("%d %d %d\n", j, counter, bare);
	printf("%d %d %d\n", add(1, 2), (*op)(3, 4), *where());
	printf("%d %d %d\n", table[3], *ptr, (int)(sizeof table / sizeof table[0]));
	printf("%d %d\n", later(5), quick());
	printf("%d %d\n", max(3, 9L), answer());
	printf("%u %d %d\n", u, w, (int)sizeof(word));
	printf("%d %d %d\n", st.c, *st.p, st.b);
	printf("%d %d %d\n", k + v, flag, (const)2.9 + (unsigned)1);
	/* an int, not a pointer or a long */
	printf("%d %d\n", (int)sizeof(add(1, 2)), (int)sizeof(*where()));
	return argc - 1;
}

later(n) { return n * n; }
