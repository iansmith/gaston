/* A selection or iteration statement is a block, and so is each of its
   substatements (C11 6.8.4p3, 6.8.5p5): an enumeration constant or a tag
   declared in one ends with it, and none is in scope before its declaration. */
int printf(const char *, ...);
enum { in = 0, K = 7 };
struct s { char a; };
typedef int T;
static void statements(void) {
    { enum { in = 1 }; printf("%d", in); }
    printf("%d\n", in);
    { printf("%d", in); int x = sizeof(enum { in = 2 }); printf("%d", in); (void)x; }
    printf("%d\n", in);
    { if (sizeof(enum { in = 3 })) printf("%d", in); printf("%d", in); }
    printf("%d\n", in);
    { if (0) ; else printf("%d", (int)sizeof(struct s { int a[in + 5]; })); printf("%d", (int)sizeof(struct s)); }
    printf("\n");
    { while (sizeof(enum { in = 4 })) { printf("%d", in); break; } printf("%d", in); }
    printf("\n");
    { do printf("%d", in); while (0 * sizeof(enum { in = 5 })); printf("%d", in); }
    printf("\n");
    { switch (sizeof(enum { in = 6 })) default: printf("%d", in); printf("%d", in); }
    printf("\n");
    { for (int i = 1; i && sizeof(enum { in = 7 }); i = 0) printf("%d", in); printf("%d", in); }
    printf("\n");
    { if (in) ; else if (sizeof(enum { in = 8 })) printf("%d", in); else printf("x"); printf("%d", in); }
    printf("\n");
    { if (0) (void)sizeof(enum { in = 9 }); else printf("%d", in); printf("%d", in); }
    printf("\n");
    { while (in < 1) if (in + 1) { enum { in = 10 }; printf("%d", in); break; } printf("%d", in); }
    printf("\n");
}
static int par(int in) { return in + K; }
static int K2(void) { return 3; }
static int shadow(void) {
    int in = 5, r;
    if (sizeof(enum { in = 1 })) r = in; else r = -1;
    return r * 10 + in;
}
static int shadow2(void) {
    int v = 5;
    { enum { v = 2 }; if (v != 2) return -1; }
    while (sizeof(enum { v = 3 })) { if (v != 3) return -2; break; }
    return v;
}
static int chain(int a) {
    if (a == 0) return 10; else if (a == 1) return 11; else if (sizeof(enum { in = 2 }) && a == in) return 12; else return in;
}
static int dangling(int a, int b) {
    int r = 0;
    if (a) if (b) r = 1; else r = 2;
    if (a) while (b--) if (b) r += 10; else r += 20; else r = 3;
    if (a) { if (b) r++; } else do r += 100; while (0);
    for (T T = 0; T < 2; T++) if (T) r += 1000; else if (!T) r += 2000;
    T t = 1;
    do if (a) switch (b) { case -1: r += t; default: break; } else for (;;) break; while (0);
    return r;
}
static int labels(int a) {
    int r = 0;
    if (a) goto in1; else in1: r = 1;
    switch (a) case 1: if (a) K1: r += 2; else r += 4;
    do r += 8; while (0); r += in;
    if (a) r += 16;
    do { r += 32; } while (0);
    return r;
}
static int tags(void) {
    struct s { char c; };
    int r = sizeof(struct s);
    if (sizeof(struct s { int a[2]; }) > 1) r = r * 10 + sizeof(struct s) / sizeof(int);
    r = r * 10 + sizeof(struct s);
    for (; sizeof(union u { char c[3]; }) == 3;) { r = r * 10 + sizeof(union u); break; }
    switch (0) default: r = r * 10 + sizeof(struct s { char c[4]; });
    return r * 10 + sizeof(struct s);
}
static int stmtexpr(int a) {
    int r = 0;
    if (({ enum { in = 4 }; in; }) == 4) r = in + 1;
    while (({ if (a) r += 10; else r += 20; a; })) { a = 0; if (r) continue; }
    for (int i = ({ int k = 0; if (a) k = 1; k; }); i < 1; i++) r += 100;
    return r + in;
}
static int hh(void) { return 4; }
static int hidden(void) {
    enum { hh = 9 };
    int r = hh;
    { int hh(void); r += hh(); }
    return r + hh;
}
int main(void) {
    statements();
    printf("%d\n", hidden());
    printf("%d %d %d %d\n", par(1), K2(), shadow(), shadow2());
    printf("%d %d %d %d\n", chain(0), chain(1), chain(2), chain(3));
    printf("%d %d %d %d\n", dangling(1, 1), dangling(1, 0), dangling(0, 1), dangling(1, 3));
    printf("%d %d %d %d\n", labels(0), labels(1), tags(), stmtexpr(1));
    return 0;
}
