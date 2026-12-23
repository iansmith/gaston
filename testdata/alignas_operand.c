/* The operand of _Alignas is any constant expression or a type name, and
   what follows is parsed as if the specifier were not there. */
int printf(const char *, ...);

enum { E = 32 };
typedef double D;
typedef int T;
typedef struct { char c[3]; } U;

struct s1 { char c; _Alignas(8) char d; };
struct s2 { char c; _Alignas(double) char d; };
struct s3 { char c; _Alignas(D) char d; };
struct s4 { char c; _Alignas(4 * 4) char d; };
struct s5 { char c; _Alignas(E) char d; };
struct s6 { char c; _Alignas(sizeof(long)) char d; };
struct s7 { char c; _Alignas(void *) char d; };
struct s8 { char c; _Alignas(0) char d; };
struct s9 { char c; _Alignas(struct s4) char d; };
struct s10 { char c; _Alignas(_Alignof(long)) char d; };
struct s11 { char c; _Alignas(4) _Alignas(16) _Alignas(8) char d; };
struct s12 { char c; _Alignas ( 0x10 ) char d; };
struct s13 { char c; char _Alignas((8)) d; };
struct s14 { char c; _Alignas(int (*)(int)) char d; };
struct s15 { char c; _Alignas(E > 16 ? 16 : 2) char d[3], e; };
struct s16 { char c; _Alignas(struct { _Alignas(8) char c; }) char d; };
struct s17 { char c; _Alignas(__typeof__(1L)) char d; };
struct s18 { char c; _Alignas(16) T T; };
struct s19 { char c; T _Alignas(16) T; };

_Alignas(64) char g64;
_Alignas(E * 4) static char g128, h128;

int main(void) {
#define P(n) printf("%d %d %d\n", n, (int)sizeof(struct s##n), (int)_Alignof(struct s##n));
    P(1) P(2) P(3) P(4) P(5) P(6) P(7) P(8) P(9) P(10)
    P(11) P(12) P(13) P(14) P(15) P(16) P(17) P(18) P(19)
    char pad;
    _Alignas(long) char l;
    _Alignas(4 * 4) char m;
    _Alignas(8) U u, v;
    for (_Alignas(8) char i = 0; i < 1; i++)
        printf("%d\n", (int)((long)&i % 8));
    {
        T _Alignas(8) T = 5, x = 6;
        printf("%d %d %d\n", T * x, (int)((long)&T % 8), (int)((long)&x % 8));
    }
    printf("%d %d %d\n", (int)((long)&g64 % 64), (int)((long)&g128 % 128), (int)((long)&h128 % 128));
    printf("%d %d %d %d\n", (int)((long)&l % 8), (int)((long)&m % 16), (int)((long)&u % 8), (int)((long)&v % 8));
    return 0;
}
