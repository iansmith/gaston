/* Assignment operators on every kind of lvalue, bit-fields and structs. */
extern int printf(const char *fmt, ...);
#define P(x) printf("%ld\n", (long)(x))
struct bf { unsigned a : 3; int b : 5; unsigned c : 24; unsigned long d : 40; signed char e; };
struct s { unsigned char uc; signed char sc; short sh; unsigned short us; int i; unsigned u; long l; float f; double d; int arr[3]; struct { signed char x; int y; } in; };
struct s gs, *gp = &gs; int gi; unsigned char guc; short gsh; unsigned gu; long gl; int garr[4]; unsigned short gua[4]; long gla[3];
int calls; int idx(int i) { calls++; return i; } struct s *ps(struct s *p) { calls++; return p; }
struct s mk(int i) { struct s r; r.uc = i; r.sc = i; r.sh = i; r.us = i; r.i = i; r.u = i; r.l = i; r.f = i; r.d = i; r.arr[0] = i; r.arr[1] = i + 1; r.arr[2] = i + 2; r.in.x = i; r.in.y = i; return r; }
#define OPS(L) L = 200; P(L); P(L += 100); P(L -= 77); P(L *= 300); P(L /= 7); P(L %= 1000); P(L <<= 5); P(L >>= 2); P(L |= 0x1234567); P(L &= 0xfff0ff); P(L ^= -1); P(L++); P(++L); P(L--); P(--L); P(L = -1); P(L >>= 1); P(L += 0.75); P(L *= 1.5); P(L);
int main(void) {
  struct s s, t, *p = &t; struct bf b = {0}; int i, j, a[4], *ip = &i; unsigned char uc; signed char sc; short sh; unsigned short us; unsigned u, *up = &u; long l; unsigned long ul; long *lp = &l;
  OPS(i) OPS(uc) OPS(sc) OPS(sh) OPS(us) OPS(u) OPS(l) OPS(ul) OPS(gi) OPS(guc) OPS(gsh) OPS(gu) OPS(gl) OPS(a[2]) OPS(garr[3]) OPS(gua[1]) OPS(gla[1])
  OPS(s.uc) OPS(s.sc) OPS(s.sh) OPS(s.us) OPS(s.i) OPS(s.u) OPS(s.l) OPS(p->uc) OPS(p->sh) OPS(p->i) OPS(p->u) OPS(s.arr[1]) OPS(p->arr[2]) OPS(gs.i) OPS(gp->us) OPS(s.in.x) OPS(p->in.y) OPS((*lp)) OPS((*ip)) OPS((*up))
  P(b.a = 9); P(b.a += 7); P(b.a++); P(b.a); P(b.b = 15); P(b.b++); P(b.b); P(b.b = -17); P(b.b >>= 1); P(--b.a); P(b.a -= 20); P(b.c = -1); P(b.c++); P(b.c); P(b.d = -1L); P(b.d += 2); P(b.d *= 1L << 39); P(b.a - 8 < 0); P(b.c - 1 < 0); P(b.e = 300); P(b.b); P(b.a); P(b.d == (b.d = 5)); P(b.a = 2.9); P(b.b = -2.9);
  s = mk(7); t = s; P(t.i + t.in.y); *p = mk(9); P(t.i); gs = *p; P(gs.u); s = i ? gs : t; P(s.i); (i ? &s : &t)->i = 4; P(s.i); s = *(i ? gp : p); P(s.i); P((s = mk(12)).l); P(mk(5).in.y); *gp = s; P(gp->i); t.in = s.in; P(t.in.y);
  calls = 0; a[1] = 5; a[idx(1)] += 3; a[idx(1)]++; ps(&s)->i += 2; ps(&s)->uc--; P(calls); P(a[1]); P(s.i); P(s.uc);
  i = j = uc = 300; P(i); P(j); uc = 255; P(uc++ + 1); P(uc); P(-uc); uc = 0; P(uc-- - 1); P(uc); P(~uc); P(!uc);
  l = (i = 70000, sh = i); P(l); P((us = -1) == 65535); P((sh = 65535) == -1); P(i = u = -1); P(l = u = -1);
  P(1 ? u : -1); P(0 ? 1ul : -1); P((1 ? sc = -1 : 0u) > 0); P((i ? uc : sc) - 256);
  { char buf[4] = {1, 2, 3, 4}; char *q = buf; P(*q++ + *q); P(*++q); P((*q)--); P(*q); *q-- = 300; P(buf[2]); P(q - buf); }
  return 0; }
