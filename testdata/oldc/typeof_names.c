/* After "typeof(...)", as after "int", a typedef name is the declared name. */
#include <stdio.h>

typedef int T;
typedef __typeof__(1) T;
typedef struct { __typeof__(T) T; } S;

static int param(__typeof__(1L) T, __typeof__(T) *q) { return sizeof T == sizeof(long) && q == 0; }

int main(void)
{
	S s = {7};
	int outer = sizeof(T);
	__typeof__(T) const *p = &s.T;
	printf("%d %d %d\n", s.T, param(1, 0), *p);
	{
		__typeof__(1.5) T = 2.5, a = T * 2;
		printf("%g %g %d\n", T, a, (int)sizeof T);
	}
	{
		const __typeof__(T) T = 3;
		printf("%d\n", T * T);
	}
	for (__typeof__('a') T = 0; T < 1; T++)
		printf("%d\n", T);
	T last = outer;
	printf("%d %d\n", last, (int)(__typeof__(T))3.7);
	return 0;
}
