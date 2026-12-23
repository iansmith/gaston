/* long long is not long, though both have 64 bits: constants and the results
   of the operators keep the difference (C11 6.3.1.8, 6.4.4.1p5). */
int printf(const char *, ...);
#define KIND(x) _Generic((x), \
    int: "int", unsigned: "uint", long: "long", unsigned long: "ulong", \
    long long: "llong", unsigned long long: "ullong", double: "double", default: "other")
#define PTR(x) _Generic((x), long *: "long*", long long *: "llong*", \
    unsigned long *: "ulong*", unsigned long long *: "ullong*", default: "other")
struct bits { long long a : 40; unsigned long long b : 40; long long c : 20; long long d : 64; };
static long long fll(void) { return 1; }
static unsigned long long (*fp)(void);
int main(void) {
    int i = 1; unsigned u = 1; long l = 1; unsigned long ul = 1; long long ll = 1; unsigned long long ull = 1;
    short s = 1; char c = 1; double d = 1; struct bits b = {1, 1, 1, 1};
    long long arr[2] = {1, 2}, *pll = arr; const long long cll = 1;

    /* constants */
    printf("%s %s %s %s %s %s\n", KIND(1), KIND(1L), KIND(1LL), KIND(1ll), KIND(1ULL), KIND(1llu));
    printf("%s %s %s %s %s %s\n", KIND(1uLL), KIND(1LLU), KIND(1ul), KIND(1lU), KIND(0x7fffffffffffffff), KIND(0xffffffffffffffff));
    printf("%s %s %s %s\n", KIND(0xffffffffffffffffLL), KIND(2147483648), KIND(0x80000000), KIND(0x80000000LL));

    /* the usual arithmetic conversions */
    printf("%s %s %s %s %s %s\n", KIND(ll + i), KIND(i + ll), KIND(ll + l), KIND(l + ll), KIND(ll + u), KIND(ll + ul));
    printf("%s %s %s %s %s %s\n", KIND(ul + ll), KIND(ull + l), KIND(l + ull), KIND(ull + ll), KIND(ull + i), KIND(l + ul));
    printf("%s %s %s %s %s %s\n", KIND(l + l), KIND(l + i), KIND(ul + u), KIND(ll * ll), KIND(ll / s), KIND(c % ll));
    printf("%s %s %s %s %s %s\n", KIND(ll & 1), KIND(1 | ull), KIND(ll ^ l), KIND(ll + d), KIND(1LL + 1), KIND(1 + 1L));

    /* operators that take the type of one operand */
    printf("%s %s %s %s %s %s\n", KIND(-ll), KIND(+ull), KIND(~ll), KIND(!ll), KIND(ll << 1), KIND(1 << ll));
    printf("%s %s %s %s %s %s\n", KIND(l >> ll), KIND(ll++), KIND(--ull), KIND(ll = 1), KIND(l = ll), KIND(ll += l));
    printf("%s %s %s %s %s %s\n", KIND(i ? ll : l), KIND(i ? l : ull), KIND(i ? i : ll), KIND((ll, l)), KIND((l, ll)), KIND(ll < l));

    /* objects, calls, casts */
    printf("%s %s %s %s %s %s\n", KIND(arr[1]), KIND(*pll), KIND(cll), KIND(fll()), KIND(fp()), KIND((long long)i));
    printf("%s %s %s %s %s %s\n", KIND((unsigned long long)l), KIND((long)ll), KIND(sizeof ll), KIND(pll - arr), KIND(*&ll), KIND(-(long)ll));

    /* bit-fields: those narrower than int promote to int */
    printf("%s %s %s %s\n", KIND(b.c + 0), KIND(b.d), KIND(b.d + 0), KIND(-b.d));

    /* typeof and pointers */
    __typeof__(ll + 1) t1 = 1; __typeof__(l + 1) t2 = 1; __typeof__(1ULL) t3 = 1; __typeof__(ul | ll) t4 = 1;
    printf("%s %s %s %s %s %s\n", PTR(&t1), PTR(&t2), PTR(&t3), PTR(&t4), PTR(pll), PTR(&l));
    printf("%lld %llu\n", t1 + 0x100000000LL * 2, t3 - 2ULL);
    return 0;
}
