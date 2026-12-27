// Conversions between pointers and integers and between pointers to different
// types without a cast. gcc 13 warns of each; the values are the same as with
// a cast.
extern int printf(const char *, ...);
typedef unsigned char uc;
struct s { int a, b; }; struct t { int x, y; };
enum e { A, B };
struct bf { unsigned lo : 5; int hi : 7; long w : 40; } bf;
int neg = -5; unsigned big = 0xfffffff0u; short sh = -3; uc ch = 200; long long ll = 0x123456789abcdefLL;
char buf[16] __attribute__((aligned(16)));
void *ret_int(void) { return neg; }
void *ret_uns(void) { return big; }
char *ret_sh(void) { return sh; }
int *ret_ch(void) { return ch; }
void *ret_const(void) { return -1; }
int trunc_int(char *p) { return p; }
short trunc_sh(char *p) { return p; }
uc trunc_ch(char *p) { return p; }
_Bool to_bool(char *p) { return p; }
long to_long(char *p) { return p; }
__int128 to_128(char *p) { return p; }
void show(const char *w, void *p) { printf("%s %lx\n", w, (unsigned long)p); }
void takes_ptrs(int a, void *p, void *q, void *r, void *s, void *t, void *u, void *v, void *w, char *x) {
  printf("%d %p %p %p %p %p %p %p %p %p\n", a, p, q, r, s, t, u, v, w, x); }
void takes_ints(int a, short b, uc c, long d, unsigned e, int f, int g, int h, short i, uc j) {
  printf("%d %d %d %ld %u %d %d %d %d %d\n", a, b, c, d, e, f, g, h, i, j); }
int sum(int *p) { return p[0] + p[1]; }
int firsts(struct s *p) { return p->a * 10 + p->b; }
int apply(int (*f)(int), int v) { return f(v); }
int twice(unsigned v) { return 2 * v; }
char *gp = 5; void *arr[] = {1, -1, 'x', 0}; long gl = buf; unsigned long gul[] = {buf + 4, "abc" };
struct { int *p; long q; } gs = {7, buf + 1};
int *wrong = buf;
char *whi = (char *)0xfedcba9876543210ul;
static __int128 st = (__int128)(char *)0xfedcba9876543210ul;
void wide(void) { __int128 a = (__int128)whi, c = (__int128)(char *)0xfedcba9876543210ul; unsigned __int128 b = (unsigned __int128)whi;
 printf("%lx %lx %lx %lx\n", (long)(a >> 64), (long)(b >> 64), (long)(c >> 64), (long)(st >> 64)); 
 __int128 d = whi; unsigned __int128 e; e = whi; printf("%lx %lx\n", (long)(d >> 64), (long)(e >> 64)); }
int main(void) {
  wide();
  char *hi = (char *)0xfedcba9876543210ul;
  show("int", ret_int()); show("uns", ret_uns()); show("sh", ret_sh()); show("ch", ret_ch()); show("const", ret_const());
  printf("%d %d %d %d %d %lx %d\n", trunc_int(hi), trunc_sh(hi), trunc_ch(hi), to_bool(hi), to_bool(0), to_long(hi), to_128(hi) == 0xfedcba9876543210ul);
  takes_ptrs(1, neg, big, sh, ch, ll, 3, -4, neg, big);
  takes_ints(hi, hi, hi, hi, hi, hi, hi, hi, hi, hi);
  bf.lo = hi; bf.hi = hi; bf.w = hi; printf("%d %d %ld\n", bf.lo, bf.hi, (long)bf.w);
  char *p = neg; int i = hi; short s = hi; p = sh; show("asg", p); printf("%d %d\n", i, s);
  p = big; show("asg2", p); p = ll; show("asg3", p); p = bf.hi; show("asg4", p);
  long two = 0x0000000700000003; struct t tv = {4, 2}; unsigned uu[2] = {8, 9}; short four[4] = {1, 0, 2, 0};
  printf("%d %d %d %d\n", sum(&two), firsts(&tv), sum(uu), sum(four));
  printf("%d\n", apply(twice, 21));
  int c = neg < 0; void *cv = c ? hi : neg; show("cond", cv); cv = !c ? hi : neg; show("cond2", cv);
  cv = c ? &two : uu; printf("%d\n", cv == &two);
  show("gp", gp); for (i = 0; i < 4; i++) show("arr", arr[i]);
  printf("%d %d %s\n", gl == (long)buf, gul[0] == (long)buf + 4, (char *)gul[1]);
  show("gs", gs.p); printf("%d %d\n", gs.q == (long)(buf + 1), (void *)wrong == buf);
  static char *sp = -2; show("sp", sp);
  int *auto_arr[3] = {neg, big, &tv}; show("aa", auto_arr[0]); show("aa", auto_arr[1]); printf("%d\n", auto_arr[2][1]);
  volatile char *vp = neg; _Atomic(char *) ap = neg; ap = big; show("at", ap); show("vp", (void *)vp);
  struct s cl = *(struct s *)&(struct t){3, 4}; int *(*fpp)(void) = ret_int; show("fpp", fpp());
  printf("%d %ld %ld\n", cl.b, (long)__builtin_object_size(neg, 0), (long)__builtin_object_size(5, 2));
  extern void *old(); show("old", old(1)); return 0;
}
void *old(a) char *a; { return a; }
