/* A parameter list is a scope (C11 6.2.1p4): a tag or an enumeration constant
   declared in one ends with it. The parameter list of a function definition
   and the body are one scope. */
int printf(const char *, ...);
enum { A = 100, B = 200 };
struct s { char c; };

void proto1(struct p *);
void proto2(union p *);
void proto3(struct p *, struct p *);
union p { int a; char b[12]; };
void proto4(enum p2 { A = 1, B } x, int (*a)[A + B]);
void proto5(enum p2 { A = 2 } x), proto6(struct s { int a[A]; } *q);
enum p2 { P2 = A + B };
struct callbacks { void (*cb)(struct s { char c[9]; } *, enum { A = 9 } k); struct s *p; char a[A]; };

static int def1(struct s { int a, b, c; } *p, int n) {
    struct s v = { 1, 2, n };
    *p = v;
    return sizeof(struct s) + p->c;
}
static int def2(struct d *p) {
    struct d { int a; long b; };
    p->b = 5;
    return sizeof *p + p->b;
}
static int def3(enum { A = 3, B = 4 } x, int a[A]) {
    int b[B];
    return x * 100 + A * 10 + sizeof b / sizeof b[0] + a[A - 1];
}
static int def4(void (*cb)(struct s { char c[7]; } *, enum { A = 7 } k), struct s *q) {
    (void)cb;
    return sizeof *q * 1000 + A;
}
static long (*def5(struct s { char c[5]; } *x, enum e { A = 5 } k))(union s { int i; } *, enum e { A = 6, B = 7 } k) {
    printf("def5 %d %d %d\n", (int)sizeof *x, (int)sizeof(struct s), A + k);
    return 0;
}
static int def6(union p { char c[3]; } *x, enum p2 { C = 30 } k) {
    { struct p { char c[2]; } y; enum p2 { C = 31 }; printf("def6 %d %d\n", (int)sizeof y, C); }
    return sizeof *x + sizeof(union p) + C + k;
}
static int block(void) {
    int f(struct b1 { int x; } *, enum { A = 6 } k, int (*)[A]);
    struct b1 { char c[3]; } v;
    enum { B = 5 };
    int g(enum { B = 6 } k, int (*)[B]), h(struct b1 { char c[B]; } *p);
    return sizeof v * 1000 + B * 100 + A;
}

int main(void) {
    int buf[3], three[3] = { 0, 0, 8 };
    long buf2[2];
    printf("file %d %d %d %d\n", A + B, (int)sizeof(struct s), (int)sizeof(union p), P2);
    printf("callbacks %d %d\n", (int)sizeof *((struct callbacks *)0)->p, (int)sizeof ((struct callbacks *)0)->a);
    printf("def1 %d %d\n", def1((void *)buf, 9), buf[2]);
    printf("def2 %d %ld\n", def2((void *)buf2), buf2[1]);
    printf("def3 %d\n", def3(7, three));
    printf("def4 %d\n", def4(0, 0));
    printf("def5 %d\n", def5(0, 1) == 0);
    printf("def6 %d\n", def6(0, 2));
    printf("block %d\n", block());
    printf("file %d %d %d %d\n", A + B, (int)sizeof(struct s), (int)sizeof(union p), P2);
    return 0;
}
