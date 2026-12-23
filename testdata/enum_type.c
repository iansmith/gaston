/* The type of an enumeration is the first of unsigned int, int, unsigned long
   and long that holds all its constants (GCC on AArch64). */
int printf(const char *, ...);
enum plain { A, B = 5 };
enum neg { N = -1, M = 5 };
enum big { BIG = 0x100000000, SMALL = 1 };
enum bigneg { BN = -1, BP = 0x80000000 };
enum high { HIGH = 0x80000000 };
enum packed { PA, PB = 200 } __attribute__((packed));
struct s { char c; enum big b; enum plain p : 3; enum neg n : 4; };
static enum big gb = BIG;
enum later *lp; /* a forward reference, a GNU extension */
enum later { L1 = 1, L2 };

int main(void) {
    enum plain a = B;
    enum neg n = N;
    enum high h = HIGH;
    printf("%d %d %d %d %d\n", (int)sizeof(enum plain), (int)sizeof(enum neg), (int)sizeof(enum big),
           (int)sizeof(enum bigneg), (int)sizeof(enum high));
    printf("%d %d %d\n", a > -1, n > -2, (enum plain)-1 < 0);
    printf("%d %d\n", h > 0, (long)h == 0x80000000L);
    printf("%lx %d\n", (long)gb, gb == BIG);
    printf("%d %d\n", (int)sizeof(struct s), a - 6 > 0);
    printf("%d\n", (int)sizeof(enum packed));
    printf("%d %d %d\n", (int)sizeof A, (int)sizeof BIG, (int)sizeof SMALL);
    struct s x = {1, BIG, B, N};
    printf("%lx %d %d\n", (long)x.b, x.p, x.n);
    printf("%d\n", _Generic(a, int: 1, unsigned: 2, default: 3) * 10 + _Generic(n, int: 1, unsigned: 2, default: 3));
    enum later l = L2;
    lp = &l;
    printf("%d %d\n", *lp, (int)sizeof *lp);
    return 0;
}
