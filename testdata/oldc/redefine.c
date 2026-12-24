/* Old programs define a macro again with another value instead of #undef
 * first. C forbids it unless the two definitions are the same; gcc takes the
 * new one and warns. */
#include <stdio.h>

#define SIZE 10
int before[SIZE];
#define SIZE 20
int after[SIZE];

#define MAX(a, b) ((a) > (b) ? (a) : (b))
#define MAX(x, y) ((x) > (y) ? (x) : (y)) /* other names: another macro */
#define MAX(x, y) ((x) < (y) ? (y) : (x))

#define TWICE(x) ((x) + (x))
#define TWICE 2 * /* function-like, then object-like */

/* the same again, up to the amount of white space: not a redefinition */
#define SAME(a,b) a  +  b /* one */
#define SAME( a, b ) a + b
#define EMPTY
#define EMPTY

/* the compiler's own */
#define __FILE__ "renamed.c"
#undef __DATE__
#ifdef __DATE__
#error __DATE__ is still defined
#endif

int main(void)
{
	printf("%d %d\n", (int)(sizeof before / sizeof before[0]), (int)(sizeof after / sizeof after[0]));
	printf("%d %d %d\n", MAX(3, 4), TWICE(5), SAME(1, 2));
	printf("%s\n", __FILE__);
	return 0;
}
