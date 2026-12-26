/* binary128 long double across the calling convention, every bit of it. */
typedef long double ld;
typedef long double _Complex cl;
typedef __builtin_va_list valist;
struct q1 { ld a; };
struct q2 { ld a, b; };
struct q4 { ld a[4]; };                 /* four: in v registers */
struct q5 { ld a[5]; };                 /* five: in memory */
struct cq { char c; ld q; int i; };     /* not homogeneous: in memory */
struct qd { ld q; double d; };          /* two types: in memory */
struct qc { cl z; ld q; };              /* three */
union qu { ld q; struct q2 two; };      /* two */
union ql { ld q; long w[2]; };          /* not FP: in x registers */

extern ld gq[3];
extern struct cq gcq;

ld narrow(int a, ld b, float c, ld d, ld e, ld f, ld g, ld h, ld i, int j, ld k, char l, ld m);
struct q1 one(struct q1 s);
struct q2 two(ld a, struct q2 s, double b);
struct q4 four(struct q2 a, struct q2 b, struct q4 s, ld x);
struct q5 five(struct q5 s, ld x);
struct cq mixedq(int n, struct cq s, struct qd t, int m, ld x);
struct qc three(struct qc s, cl z);
union qu unionq(union qu u, ld x);
union ql unionl(int a, union ql u, ld x);
cl complexq(cl a, ld b, cl c);
ld (*pickq(int n))(ld, ld);
/* q ld, z complex, 2 q2, 4 q4, 5 q5, m cq, i int, d double, u union ql */
void showq(const char *fmt, ...);
void showqs(const char *fmt, valist ap);
