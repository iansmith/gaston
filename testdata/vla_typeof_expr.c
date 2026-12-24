#include <stdio.h>
static int calls; static int f(void) { calls++; return 1; }
#define T(...) (calls = 0, ({ __VA_ARGS__; }), printf("%d %s\n", calls, #__VA_ARGS__))
int main(void) {
	int n = 3, m[3][3] = {{1,2,3},{4,5,6}}; int (*p)[n] = m; int a[n][n]; int i = 0;
	T(__typeof__(p[f()]) c);
	T(__typeof__(p + f()) c);
	T(__typeof__(p + f()) c = p + f());
	T(__typeof__(*(p + f())) c);
	T(__typeof__(p[0][f()]) c);
	T(__typeof__(a[f()]) c);
	T(__typeof__(&a[f()]) c);
	T(typedef __typeof__(a[f()]) U; U x, y);
	T((__typeof__(a[f()]) *)0);
	T(sizeof(__typeof__(a[f()])));
	T(sizeof(__typeof__(p + f())));
	T(static __typeof__(p + f()) c);
	T((__typeof__(p + f())){p});
	T(__builtin_types_compatible_p(__typeof__(p + f()), int));
	T(_Alignof(__typeof__(a[f()])));
	T(__typeof__((f(), p)) c);
	T(__typeof__(f() ? p : 0) c);
	T(__typeof__(sizeof a[f()]) c);
	T(__typeof__(__typeof__(a[f()]) *) c);
	T(__auto_type c = p + f());
	T(for (__typeof__(p + f()) c = p; c < p + 2; c++));
	T(int g(__typeof__(p + f()) c));
	T(__typeof__(p[i++]) c);
	printf("%d\n", i);
}
