/* Complex values across the calling convention. float and double _Complex are
   homogeneous aggregates of two; so is long double _Complex, of two quads.
   gaston's 16-byte long double holds a double in its low half (wide.h): the gcc
   side reads long double _Complex through a struct of two 16-byte vectors,
   which travels exactly as two binary128 do. The comments on the registers
   below are for that mode. */
typedef float _Complex cf;
typedef double _Complex cd;
#ifdef GASTON
typedef long double _Complex cl;
#define MAKEL(z, r, i) ((z) = __builtin_complex((long double)(r), (long double)(i)))
#define REL(z) ((double)__real__(z))
#define IML(z) ((double)__imag__(z))
#elif defined(LD64)
/* gaston under -mlong-double-64: two doubles. */
typedef double _Complex cl;
#define MAKEL(z, r, i) ((z) = __builtin_complex((double)(r), (double)(i)))
#define REL(z) (__real__(z))
#define IML(z) (__imag__(z))
#else
typedef double quad __attribute__((vector_size(16)));
typedef struct { quad re, im; } cl;
#define MAKEL(z, r, i) ((z).re = (quad){ (r), 0.0 }, (z).im = (quad){ (i), 0.0 })
#define REL(z) ((z).re[0])
#define IML(z) ((z).im[0])
#endif
typedef __builtin_va_list valist;

struct l2 { long a, b; };
struct d2 { double a, b; };
struct cc { cd a, b; };              /* four doubles: a homogeneous aggregate */
struct ff { cf a; float b, c; };     /* four floats */
struct c5 { cd a, b; double c; };    /* five: in memory */
struct mix { char c; cf f; cd d; };  /* not homogeneous: in memory */
struct arr { cf a[2]; };
union ud { cd z; double a[2]; };
struct lc { cl z; };

extern cd gcd;
extern cf gcf[3];
extern struct mix gmix;

cf addf(cf a, cf b);
cd addd(cd a, cd b);
cl swapl(cl a, cl b);
cd conjd(cd z);
cf scalef(float x, cf z);
/* b, c and d take d1 to d6; e does not fit in d7 and goes to the stack whole,
   and so does everything after it. */
cd spill(double a, cd b, cd c, cd d, cd e, double f, cf g, float h);
/* The first quad pair takes v0 and v1, ... the fifth goes to the stack. */
cl spilll(cl a, int n, cl b, cl c, cl d, cl e, cf f);
cd mixed(int a, cd z, long b, struct l2 s, cf w, char c, struct d2 t, cl q, long d,
         long e, long f, long g, long h, cd y);
struct cc swapcc(struct cc s);
struct ff rotff(struct ff s);
struct c5 negc5(struct c5 s);
struct mix incmix(struct mix s);
struct arr revarr(struct arr s);
union ud negud(union ud u);
struct lc inclc(struct lc s);
cd sumarray(const cd *p, int n);
void fill(cf *p, int n);
/* Each letter of fmt is an argument: f d l complex, i int, r double,
   c struct cc, m struct mix. The result is the sum. */
cd vsum(const char *fmt, ...);
cd vsumlist(const char *fmt, valist ap);
cd through(cd (*fn)(cf, cd, cl), cf a);
cf (*pick(int which))(cf, cf);
