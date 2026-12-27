// Corners: parameters and results of every class through a trampoline, inlining,
// va_copy, loops whose steps are nested functions, and nested goto.
#include <stdio.h>
#include <stdarg.h>
static inline __attribute__((always_inline)) int ai(int x) { int g(int k) { return k + x; } int (*volatile p)(int) = g; return p(1); }
int vf(int n, ...) { va_list ap; va_start(ap, n); int f(va_list *p) { return va_arg(*p, int); } int g(void) { va_list c; va_copy(c, ap); int r = va_arg(c, int); va_end(c); return r; } int r = g() * 10 + f(&ap); va_end(ap); return r; }
_Complex float cf(_Complex float z) { _Complex float sq(void) { return z * z; } return sq() + sq(); }
__int128 wide(__int128 a, char c, __int128 b) { __int128 add(char d, __int128 e) { return a + b + c + d + e; } __int128 (*p)(char, __int128) = add; return p(1, 2); }
_Float16 half(_Float16 a) { _Float16 f(_Float16 b) { return a * b; } _Float16 (*p)(_Float16) = f; return p(2); }
struct hfa { float a, b, c; }; struct e {};
struct hfa hf(struct hfa x) { struct hfa f(struct hfa y, struct e z) { return (struct hfa){ x.a + y.b, x.b, y.c }; } struct hfa (*p)(struct hfa, struct e) = f; return p(x, (struct e){}); }
int sw(int n) { enum { A = 1, B }; int f(int k) { switch (k) { case A: return 10; case B: return n; default: return sizeof(enum { C, D }) + D; } } return f(1) + f(2) + f(3); }
int bf(void) { struct { int a : 3; unsigned b : 7; _Bool c : 1; } s = { 1, 2, 1 }; void f(void) { s.a--; s.b += 126; s.c ^= 1; } f(); return s.a * 100 + s.b * 10 + s.c; }
int loop(int n) { int i, t = 0; void step(void) { i += 2; } for (i = 0; i < n; step()) { if (i == 4) continue; t += i; } do step(); while (i < 30); return t * 100 + i; }
int vlap(int n, int a[n][n + 1]) { int f(int r) { int s = 0; for (int j = 0; j <= n; j++) s += a[r][j]; return s + sizeof a[0]; } return f(n - 1); }
int ptrvla(int n) { int (*p)[n] = __builtin_alloca(3 * sizeof *p); void set(int r, int (*q)[n]) { for (int i = 0; i < n; i++) q[r][i] = r * n + i; } for (int r = 0; r < 3; r++) set(r, p); int get(int r) { return (*(p + r))[n - 1] + (int)sizeof *p; } return get(2); }
int logic(int n) { int c = 0; int t(void) { c++; return 1; } int f(void) { c += 10; return 0; } int r = (n && t()) || f(); r += n ? t() : f(); r += (f(), t()) , r += !f(); return r * 1000 + c; }
int fnname(void) { const char *f(void) { return __FUNCTION__; } return __builtin_strcmp(f(), "f") == 0 && __builtin_strcmp(__PRETTY_FUNCTION__, "fnname") == 0; }
int strs(int k) { char s[] = "hello"; char *t = s; void up(void) { for (char *p = s; *p; p++) *p -= 32; } up(); return t[k]; }
static int deepg(int n) { __label__ L; int k = 0; int a(int d) { int b(int e) { int c(int f) { k += f; if (k > 50) goto L; return a(d + 1); } return c(e + 1); } return b(d + 1); } a(n); L: return k; }
int nl(int n) { __label__ a, b; int k = 0; void f(int i) { k++; if (i) goto a; goto b; } f(n); a: k += 10; if (k < 40) f(1); f(0); b: return k; }
int stat(void) { static int (*p)(int) = ai; int f(void) { return p(4); } return f(); }
int later = 5;
int before(void) { int f(void) { return later; } int later = 7; return f() * 10 + later; }
int main(void) { __int128 w = wide((__int128)1 << 70, 2, 3); struct hfa h = hf((struct hfa){ 1, 2, 3 }); _Complex float z = cf(1 + 2.0fi);
 int m[2][3] = { { 1, 2, 3 }, { 4, 5, 6 } };
 printf("%d %d %g %g %ld %ld %g\n", ai(3), vf(2, 7, 8), __real__ z, __imag__ z, (long)(w >> 64), (long)w, (double)half(3));
 printf("%g %g %g %d %d %d %d %d\n", h.a, h.b, h.c, sw(5), bf(), loop(9), vlap(2, m), ptrvla(4));
 printf("%d %d %d %d %d %d %d\n", logic(1), logic(0), fnname(), strs(1), deepg(1), nl(1), stat()); printf("%d\n", before()); return 0; }
