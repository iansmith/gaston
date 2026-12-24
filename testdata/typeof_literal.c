/* typeof(expression) in the type name of a compound literal: directly, through
   a typedef, with an array declarator, at file scope and for a struct. */
#include <stdio.h>
struct point { int x; double y; };
struct point origin = { 3, 0.5 };
static int *file_scope = (__typeof__(origin.x)[2]){ 40, 2 };
int main(void) {
    struct point *p = &origin;
    int n = 5;
    typedef __typeof__(p->x) X;
    int *a = (__typeof__(p->x)[1]){ n + 1 };
    int *b = (X[1]){ 9 };
    int c = (__typeof__(n)){ 12 };
    struct point q = (__typeof__(*p)){ .y = 2.5, .x = n };
    double *d = (__typeof__(p->y)[3]){ [2] = 1.25 };
    printf("%d %d %d\n", *a, *b, c);
    printf("%d %g %g %g\n", q.x, q.y, d[0], d[2]);
    printf("%d %zu\n", file_scope[0] + file_scope[1], sizeof((__typeof__(p->y)[3]){ 0 }));
    return 0;
}
