/* The result of an operation that overflows is no constant expression (C11
   6.6p4). gcc 13 folds it and says so with -pedantic. See
   TestOverflowInConstantExpression. */
#define MAX 2147483647
int a1 = MAX + 1;
long a2 = 9223372036854775807 + 1;
int a3 = -(-MAX - 1);
int a4 = ~(MAX + 1);
int a5 = (MAX + 1) & 1;
int a6 = MAX * 2 / 2;
double a7 = MAX + 1;
_Bool a8 = MAX + 1;
char *a9 = (char *)(long)(MAX + 1);
int b1 = (int)1e10;
int b2[] = {1, MAX + 1};
struct { int b : 3; } b3 = {MAX + 1};
enum { C1 = MAX + 1, C2 = 5 };
enum { C3 = (long)(MAX + 1) & 1, C4 = (int)1e10 };
_Static_assert(MAX + 1, "");
int d1(int c) { switch (c) { case MAX + 1: return 1; } return 0; }
int d2(void) { static int k = MAX + 1; return k; }
int d3(int x[MAX + 1 + MAX + 3]) { return x[0]; }
int d4(void) { int x[(MAX + 1 < 0) + (1 << 32) + 1]; return sizeof x; }
/* No overflow in a constant expression. */
int e1(void) { int k = MAX + 1; return k + (MAX + 1); }
unsigned e2 = 4294967295u + 1;
int e3 = !(MAX + 1);
int e4 = 1 ? 2 : MAX + 1;
int e5 __attribute__((aligned((MAX + 1 < 0) + 7)));
int e6[4], *e7 = e6 + ((MAX + 1) & 1);
/* Each bound is told of once, wherever it is. */
int q1(int a[(1 << 32) + 1]) { return 1; }
int q2(int a[(1 << 32) + 1]);
int q3(int (*a)[(1 << 32) + 1]) { return sizeof *a; }
int q4(void) { return sizeof(int[(1 << 32) + 1]); }
int q5(void *p) { return (*(int (*)[(1 << 32) + 1])p)[0]; }
int q6(void) { struct { int (*p)[(1 << 32) + 1]; } a; return sizeof a; }
int q7(void) { typedef int T[(1 << 32) + 1]; T a; return sizeof a; }
int q8(void) { extern int g(int a[(1 << 32) + 1]); return 1; }
int q9(void) { static int (*p)[(1 << 32) + 1]; return sizeof *p; }
int q10(int n) { int a[n + (1 << 32) + 1]; return sizeof a; }
int q11(int n) { int a[(1 << 32) + 1][n]; return sizeof a; }
