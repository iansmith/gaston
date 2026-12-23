/* _Generic selects the association whose type is compatible with the type
   of the controlling expression after lvalue conversion (C11 6.5.1.1). */
int printf(const char *, ...);
struct a { int x; };
struct b { int x; };
union u { int x; };
enum e { E0 };
enum big { BIG = 0x100000000 };
typedef unsigned long size;
typedef struct a A;
static int fi(int x) { return x; }
static long fl(long x) { return x; }
static void fv(void) {}

#define KIND(x) _Generic((x), \
    _Bool: "bool", char: "char", signed char: "schar", unsigned char: "uchar", \
    short: "short", unsigned short: "ushort", int: "int", unsigned: "uint", \
    long: "long", unsigned long: "ulong", long long: "llong", unsigned long long: "ullong", \
    float: "float", double: "double", long double: "ldouble", \
    default: "other")

#define PTR(x) _Generic((x), \
    void *: "void*", const void *: "cvoid*", char *: "char*", const char *: "cchar*", \
    unsigned char *: "uchar*", int *: "int*", const int *: "cint*", int **: "int**", \
    long *: "long*", long long *: "llong*", unsigned long *: "ulong*", double *: "double*", \
    struct a *: "a*", struct b *: "b*", union u *: "u*", enum e *: "e*", \
    int (*)[3]: "int(*)[3]", int (*)[4]: "int(*)[4]", \
    int (*)(int): "int(*)(int)", long (*)(long): "long(*)(long)", void (*)(void): "void(*)(void)", \
    default: "other")

#define AGG(x) _Generic((x), struct a: "a", struct b: "b", union u: "u", default: "other")

int main(void) {
    _Bool b = 1; char c = 'c'; signed char sc = 1; unsigned char uc = 1; short s = 1; unsigned short us = 1;
    int i = 1; unsigned u = 1; long l = 1; unsigned long ul = 1; long long ll = 1; unsigned long long ull = 1;
    float f = 1; double d = 1; long double ld = 1;
    const int ci = 1; volatile long vl = 1; int arr[3] = {0}, arr4[2][4] = {{0}};
    struct a sa = {1}; struct b sb = {2}; union u su = {3}; A ta = {4}; enum e e = E0; enum big big = BIG; size sz = 1;
    void *vp = 0; const char *ccp = "x"; int *ip = &i; long *lp = &l; long long *llp = &ll;
    struct { int a : 3; unsigned b : 3; } bits = {1, 1};

    printf("%s %s %s %s %s %s\n", KIND(b), KIND(c), KIND(sc), KIND(uc), KIND(s), KIND(us));
    printf("%s %s %s %s %s %s\n", KIND(i), KIND(u), KIND(l), KIND(ul), KIND(ll), KIND(ull));
    printf("%s %s %s %s\n", KIND(f), KIND(d), KIND(ld), KIND(ip));
    /* lvalue conversion: qualifiers go, and what the operators yield */
    printf("%s %s %s %s %s %s\n", KIND(ci), KIND(vl), KIND(c + c), KIND(s + us), KIND(i + u), KIND(l + ul));
    printf("%s %s %s %s %s %s\n", KIND('a'), KIND(1.0f), KIND(1u), KIND(1L), KIND(sizeof i), KIND(ip - ip));
    printf("%s %s %s %s %s %s\n", KIND(e), KIND(E0), KIND(big), KIND(sz), KIND(i ? l : c), KIND(!d));
    printf("%s %s %s %s\n", KIND(bits.a + 0), KIND(bits.b + 0), KIND(f + d), KIND(f * ld));

    printf("%s %s %s %s %s %s\n", PTR(vp), PTR(ccp), PTR(ip), PTR(lp), PTR(llp), PTR(&ip));
    printf("%s %s %s %s %s %s\n", PTR("lit"), PTR(arr), PTR(&arr), PTR(arr4), PTR(&ci), PTR(&ul));
    printf("%s %s %s %s %s %s\n", PTR(&sa), PTR(&sb), PTR(&su), PTR(&ta), PTR(&e), PTR(&uc));
    printf("%s %s %s %s %s %s\n", PTR(fi), PTR(&fi), PTR(fl), PTR(fv), PTR(&d), PTR(&f));
    printf("%s %s %s %s %s\n", PTR((const void *)0), PTR((char *)0), PTR(&c), PTR(&sz), PTR(0));

    printf("%s %s %s %s %s\n", AGG(sa), AGG(sb), AGG(su), AGG(ta), AGG(i));

    /* the controlling expression is not evaluated; only the selected expression is */
    int n = 0;
    int r = _Generic(n++, int: (n += 10), long: (n += 100), default: (n += 1000));
    printf("%d %d\n", n, r);
    /* const int is not compatible with int, so it may be listed with it */
    printf("%d %d\n", _Generic(ci, int: 1, const int: 2), _Generic(&ci, int *: 1, const int *: 2));
    /* a generic selection is an lvalue, a function designator, a constant, as its result is */
    _Generic(i, int: i, long: l) = 7;
    printf("%d %d %d\n", i, _Generic(l, long: fl, int: fi)(8) == 8, (int)sizeof(char[_Generic(0, int: 5, default: 9)]));
    return 0;
}
