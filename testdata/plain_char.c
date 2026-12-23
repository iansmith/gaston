/* Plain char is unsigned on AArch64 Linux; signed char is a type of its own. */
#include <limits.h>
#include <stdint.h>
extern int printf(const char *fmt, ...);
#define P(x) printf("%ld\n", (long)(x))
struct s { char c; signed char s; unsigned char u; int8_t i; };
char gc = -1; signed char gs = -1; signed char ga[3] = {-1, -2, 300}; char gca[3] = {-1, -2, 3};
int8_t g8 = 200;
char rc(int x) { return x; }
signed char rs(int x) { return x; }
int8_t r8(int8_t x) { return x; }
int pc(char c) { return c; }
int ps(signed char c) { return c; }
int g1 = (char)-1 < 0, g2 = '\xff'; double gd = (char)-1; char gf = 200.9;
#define OPS(L) L = 200; P(L); P(L += 100); P(L -= 77); P(L *= 300); P(L /= 7); P(L %= 1000); P(L <<= 5); P(L >>= 2); P(L ^= -1); P(L++); P(--L); P(L = -1); P(L >>= 1); P(L += 0.75); P(L *= 1.5); P(L);
int main(void) {
    char c = -1; signed char s = -1; struct s st = {-1, -1, -1, -1}; struct s *p = &st;
    char ca[4] = "\xff\x80"; signed char sa[4]; signed char *sp = sa; char *cp = ca;
    P(gc); P(gs); P(ga[1]); P(ga[2]); P(gca[1]); P(g8); P(c); P(s); P(c < 0); P(s < 0);
    P(st.c); P(st.s); P(st.u); P(st.i); P(p->c); P(p->s);
    sa[0] = 200; sa[1] = -5; sa[2] = c; P(sa[0]); P(sa[1]); P(sa[2]); P(sp[1]); P(*sp); P(*(sp + 1));
    P(ca[0]); P(ca[1]); P(*cp); P(cp[1]); P(ca[0] == 0xff); P("\xf0"[0]);
    P(rc(-1)); P(rs(-1)); P(rc(511)); P(rs(255)); P(r8(130)); P(pc(-2)); P(ps(-2)); P(ps(254));
    P(CHAR_MIN); P(CHAR_MAX); P(SCHAR_MIN); P(SCHAR_MAX); P(sizeof(signed char)); P(sizeof st);
    P('\xff'); P('a'); c++; P(c); c--; P(c); s--; P(s); s >>= 1; P(s); c >>= 1; P(c);
    s = 127; s++; P(s); P(s++); P(++s);
    P((char)300); P((signed char)200); P((signed char)-129); P(s ? c : s); P(sizeof(s ? c : s));
    { signed char *q = (signed char *)cp; P(q[0]); P(*q); P(&sa[2] - sa); }
    P(g1); P(g2); P(gd); P(gf); P((short)(char)-1); P(pc(200) > 0); OPS(c) OPS(s) OPS(ca[1]) OPS(p->c) OPS(p->s) OPS(gc)
    { double d = c = 200; P(d); P(c = -1.0); P(c * 1.5); }
    return 0;
}
