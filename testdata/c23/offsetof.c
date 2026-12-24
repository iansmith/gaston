#include <stddef.h>
#include <stdio.h>
struct in { int b, c[4]; };
struct s { char a; struct in in[3]; union { long v; char w[3]; }; int m[2][3]; };
static unsigned long at(int i) { return __builtin_offsetof(struct s, in[i].c[i + 1]); }
static int calls;
static int next(void) { return ++calls; }
int fixed[__builtin_offsetof(struct s, in[1].c[2])];
int main(void) {
    printf("%zu %zu %zu\n", at(0), at(2), sizeof fixed);
    printf("%zu %zu %zu\n", offsetof(struct s, w[2]), offsetof(struct s, m[1]), offsetof(struct s, in->c));
    printf("%zu %zu\n", __builtin_offsetof(struct { char a, b; long c; }, c), offsetof(struct s, m[next()][next()]));
    printf("%d %d\n", calls, _Generic(offsetof(struct s, v), unsigned long: 1, default: 0));
    int *p = offsetof(struct s, a);
    printf("%d\n", p == NULL);
    return 0;
}
