#include <stdio.h>
static int calls; static int f(void) { calls++; return 3; }
#define T(e) (calls = 0, (void)(e), printf("%d %s\n", calls, #e))
int main(void) {
	int n = 3, m[3][3]; int (*p)[n] = m; int a[n];
	T(sizeof(int[f()]));
	T(sizeof(int (*)[f()]));
	T(sizeof(int (**)[f()]));
	T(sizeof(int (*[2])[f()]));
	T(sizeof(int (*[f()])[f()]));
	T(sizeof(int (*(*)[f()])[2]));
	T(sizeof(int (*)[f()][f()]));
	T(sizeof(int[f()][f()]));
	T(sizeof((int (*)[f()])p));
	T(sizeof(*(int (*)[f()])p));
	T(sizeof((*(int (*)[f()])p)[0]));
	T(sizeof(__typeof__(int (*)[f()])));
	T(sizeof(__typeof__(int[f()])));
	T(sizeof(__typeof__(f())));
	T(sizeof(__typeof__(a[f()])));
	T(sizeof(__typeof__(p + f())));
	T(sizeof(p[f()]));
	T(sizeof(p + f()));
	T(sizeof(int (*)(int (*)[f()])));
	T(_Alignof(int[f()]));
	T(_Alignof(int (*)[f()]));
	T(__alignof__(p[f()]));
	T(__alignof__(*(int (*)[f()])p));
	T((int (*)[f()])p);
	T(__builtin_types_compatible_p(int (*)[f()], int (*)[3]));
	T(__builtin_choose_expr(1, 2, sizeof(int[f()])));
	T(_Generic(p, int (*)[3]: 1, default: sizeof(int[f()])));
	T(1 ? 2 : sizeof(int[f()]));
	T(0 && sizeof(int[f()]));
	T(sizeof(sizeof(int[f()])));
	T(sizeof(int[sizeof(int[f()])]));
	T(sizeof(int[f() ? 3 : 4]));
	T(sizeof(struct { char c[3]; }));
	T(({ __typeof__(int (*)[f()]) q = p; (*q)[1]; }));
	T(({ typedef int U[f()]; sizeof(U) + sizeof(U); }));
	T(({ typedef int (*U)[f()]; sizeof(U); }));
	T(({ int b[f()]; __typeof__(b) c; sizeof c; }));
	T(({ int b[f()]; __typeof__(b[f()]) c; sizeof c; }));
	T(({ int c[f()] = {}; c[2]; }));
}
