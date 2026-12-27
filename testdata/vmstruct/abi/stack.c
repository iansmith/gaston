// Every form that allocates such a structure, a great many times: what it takes
// from the stack is released. gcc 13 without optimization does not release all.
#include <stdio.h>
#include <string.h>
static unsigned long sp(void) { return (unsigned long)__builtin_frame_address(0); }
static int callee(int n, struct S { char a[n]; int k; } s) { return s.k + s.a[n - 1]; }
static void cl(void *p) { *(char *)p = 99; }
static long f(int n, int iter) {
  struct S { char a[n]; int k; } s, t; int (*g)() = (int (*)())callee; long r = 0;
  memset(&s, 3, sizeof s); s.k = 5;
  unsigned long before = 0; (void)before;
  for (int i = 0; i < iter; i++) {
    r += g(n, s);
    r += ({ struct S q; q = s; q.k = i & 7; q; }).k;
    r += ({ struct S q __attribute__((cleanup(cl))); q = s; q; }).a[0];
    t = ({ struct S q __attribute__((cleanup(cl))); q = s; q; }); r += t.a[0];
    r += g(n, ({ struct S q; q = s; q; }));
    if (i & 1) ({ struct S q; q = s; if (i & 2) continue; q; });
    { struct S q; q = s; if (i % 5 == 0) goto next; r += q.k; if (i % 7 == 0) continue; }
    switch (i & 3) { case 0: { struct S q = {}; r += q.k; break; } default: ; }
  next:;
    (void)(i & 1 ? s : t);
#ifndef NOCHECK
    unsigned long now = ({ int v[1]; sp(); });
    if (!before) before = now;
    if (now != before) { printf("moved at %d\n", i); return 0; }
#endif
  }
  return r;
}
int main(void) { printf("%ld\n", f(1000, 50000)); printf("%ld\n", f(3, 500000)); return 0; }
