/* What C99 asks of inline functions, and gcc and gaston report without being
   asked. inline_c99.said lists it, line by line. */
#include <stdio.h>

static int hidden = 40;
static int twice(int x) { return 2 * x; }

inline int never(void);

/* Inline definitions: they do not define the function for other files, and
   this file does not call them. */
inline int counter(void)
{
	static int calls;
	static const int step = 1;
	return calls += step;
}

inline int peek(void) { return hidden + twice(1); }

/* Not inline definitions: one says extern, one is static, one has a
   declaration that is not inline. */
extern inline int outside(void)
{
	static int calls;
	return ++calls + hidden;
}

static inline int inside(void)
{
	static int calls;
	return ++calls + twice(hidden);
}

inline int both(void)
{
	static int calls;
	return ++calls + hidden;
}
int both(void);

static int with(inline int x) { return x + 1; }

inline int main(void);

int main(void)
{
	int a = outside(), b = outside();
	int c = inside(), d = inside();
	int e = both(), f = both();

	printf("%d %d\n", a, b);
	printf("%d %d\n", c, d);
	printf("%d %d\n", e, f);
	printf("%d\n", with(1));
	return 0;
}
