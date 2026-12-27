// Every use of the value of a structure whose size is known at run time. With
// FIXED the bounds are constants, and the program must print the same: gcc 13
// compiles only that one, it has an internal error on "va_arg(ap, struct S).k".
#include <stdio.h>
#include <string.h>
#include <stdarg.h>
#include <alloca.h>
#ifdef FIXED
#define N 5
#else
#define N n
#endif
#define M (N + 1)
#define ST2 int k[N]; char e[N]
static void fill(void *p, int n, int s) { unsigned char *c = p; for (int i = 0; i < n; i++) c[i] = s + i * 7; }
static unsigned sum(void *p, int n) { unsigned char *c = p; unsigned h = 1; for (int i = 0; i < n; i++) h = h * 31 + c[i]; return h; }
static void trash(void) { volatile char b[4000]; memset((char *)b, 0xee, sizeof b); }
static int L(const char *s, int v) { printf("%s%d ", s, v); return v; }
#define ST struct S { char h; int a[N]; short t; struct { int x, y; } in; char z[3]; }
static int byval_(int n, int before, ST x, int after) { x.t++; x.a[0] += before; int r = x.t * 3 + x.a[N-1] + x.in.y + x.z[2] + after + (int)sizeof x; memset(&x, 0, sizeof x); trash(); return r; }
static int many_(int n, int a, int b, int c, int d, int e, int f, int g, ST x, double q, struct S *y, struct T { ST2; } z) { return a+b+c+d+e+f+g+x.t+(int)q+y->in.x + z.k[0]; }
static int va(int n, int c, ...) { ST; struct S t; va_list ap; va_start(ap, c); int r = 0;
  while (c--) { int i = va_arg(ap, int); t = va_arg(ap, struct S); r = r * 5 + i + t.a[N-1] + t.in.x + t.z[1]; double d = va_arg(ap, double); r += d; }
  r = r * 3 + va_arg(ap, struct S).in.y; r += va_arg(ap, struct S).a[N-1]; (void)va_arg(ap, struct S); r += va_arg(ap, int); va_end(ap); return r; }
static void f(int n) {
  int (*byval)() = (int (*)())byval_, (*many)() = (int (*)())many_;
  ST; struct S s, t, u, *p = &t, v[3], w[M];
  int i, k = 0;
  fill(&s, sizeof s, 3); fill(&t, sizeof t, 40); fill(v, sizeof v, 9); fill(w, sizeof w, 100);
  u = s; printf("%u %u ", sum(&u, sizeof u), sum(&s, sizeof s));
  u = v[1] = *p; printf("%u ", sum(v, sizeof v));
  u = n > 3 ? s : t; printf("%u ", sum(&u, sizeof u));
  u = (L("c", 1), w[n / 2]); printf("%u ", sum(&u, sizeof u));
  w[L("i", 0)] = w[M - 1]; printf("%u ", sum(w, sizeof w));
  *p = *p; p[0] = s; printf("%u\n", sum(&t, sizeof t));
  p = v; p++; p += 1; printf("%d %d ", (int)(p - v), (int)((char *)p - (char *)v)); p -= 1; printf("%d ", (int)(&v[2] - p)); printf("%d ", p == v + 1); p--; printf("%d\n", p == v);
  printf("%d ", byval(n, 1, s, 2)); printf("%d ", byval(n, 1, *p, 2)); printf("%d ", byval(n, 1, p[1] = s, 2)); printf("%u ", sum(&s, sizeof s));
  printf("%d ", byval(n, 1, (k++, s), k)); printf("%d ", byval(n, byval(n, 5, t, 6), s, byval(n, 7, v[2], 8)));
  struct T { ST2; } z; fill(&z, sizeof z, 55);
  printf("%d ", many(n, 1, 2, 3, 4, 5, 6, 7, s, 8.5, &t, z));
  printf("%d\n", va(n, 2, 5, s, 1.5, 6, t, 2.5, u, v[1], w[0], 77));
  char *al; i = byval(n, (al = alloca(20), strcpy(al, "alloca kept"), 3), s, 4); trash(); printf("%d %s\n", i, al);
  /* statement expressions */
  u = ({ struct S q; fill(&q, sizeof q, 21); q; }); trash(); printf("%u ", sum(&u, sizeof u));
  u = ({ struct S q[N]; fill(q, sizeof q, 22); q[N - 1]; }); printf("%u ", sum(&u, sizeof u));
  printf("%d ", ({ struct S q; q = s; q.t++; q; }).t); printf("%d ", ({ struct S q; q = s; q; }).a[N - 1]);
  printf("%d ", (n > 2 && ({ struct S q; q = s; q; }).h) + (n > 100 && ({ struct S q; q = s; q; }).h));
  printf("%d ", byval(n, 1, ({ struct S q; q = s; q.t = 9; q; }), 2)); trash();
  printf("%d ", byval(n, 1, ({ struct S q; q = s; q.t = 9; q; }), ({ struct S q; q = t; q; }).t));
  printf("%d ", ({ ({ struct S q; q = s; q.t = 19; q; }); }).t);
  printf("%d ", ({ struct S o; o = ({ struct S q; q = s; q.t = 29; q; }); o; }).t);
  printf("%d ", (L("x", 3), ({ struct S q; q = s; q.t = 39; q; })).t);
  (void)({ struct S q; q = s; q; }); ({ struct S q; q = s; q; });
  for (i = 0; i < 3; i++) { u = ({ struct S q; q = s; if (i == 1) continue; q.t = i; q; }); printf("[%d] ", u.t); }
  printf("%u %u\n", sum(&s, sizeof s), sum(&t, sizeof t));
}
int main(void) { f(5); return 0; }
