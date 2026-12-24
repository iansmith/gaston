/* Functions with internal linkage and no definition. The compiler asks for a
   definition of one that an expression names, unless the expression is the
   operand of sizeof, typeof or _Alignof. This program has no such use: it
   links, and nothing is said of it. */
#include <stdio.h>

struct pair { char a; double b; };

static struct pair never(void);  /* in sizeof, typeof and _Alignof only */
static int later(int);           /* defined after its use */
static int shadowed(void);       /* a variable has the name where it is used */
static int unused(void);

static int twice(int (*f)(int), int x) { return f(f(x)); }

int main(void) {
	__typeof__(never()) p = { 'x', 1.5 };
	int shadowed = 3;
	printf("%d %d\n", (int)sizeof(never()), (int)_Alignof(__typeof__(never())));
	printf("%d %d\n", (int)sizeof never().b, (int)__alignof__(never().a));
	printf("%d\n", (int)sizeof(_Generic(never().a, char: never().b, default: never())));
	printf("%d %d\n", twice(later, 1), shadowed);
	printf("%c %g\n", p.a, p.b);
	return later(40);
}

static int later(int x) { return x + 2; }
