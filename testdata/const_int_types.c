/* Integer constant expressions have types: enumerators, array sizes,
   bit-field widths, static assertions and case labels. */
extern int printf(const char *fmt, ...);
#define P(x) printf("%ld\n", (long)(x))
enum { A = (unsigned char)300, B = (signed char)200, C = -1 < 0u, D = -1 < 0, E = 1 | 6, F = 7 & ~2, G = 5 ^ 1, H = 'a' + 1, I = -7 / 2, J = -7 % 3,
       K = (int)3.7, L = (short)-1 == -1, M = 1 ? 2 : 3, N = 1 || 1 / 0, O = 0 && 1 / 0, Q = (unsigned)-1 >> 28, R = -16 >> 2, T = !5, U = - -3, V = -1 < (long)sizeof(int), W = -1 < sizeof(int), X = 1 == 1 != 0,
       Y = A == 44 ? H : I, Z = (char)-1 };
_Static_assert((unsigned char)-1 == 255, "conv"); _Static_assert(~0u == 4294967295, "u32"); _Static_assert(-1 > 0u, "usual"); _Static_assert((char)-1 > 0, "plain char");
char buf[(unsigned char)260]; char b2[1 << 3 | 1];
struct bf { int x : 'a' - 'A' - 27; };
int sw(int x) { switch (x) { case 4294967295u: return 1; case (unsigned char)257: return 2; case 'a': return 3; case 1L << 32 | 9: return 4; default: return 0; } }
int swu(unsigned x) { switch (x) { case -1: return 1; case 0x80000000: return 2; default: return 0; } }
int swl(long x) { switch (x) { case 4294967295u: return 1; case -1: return 2; case 1L << 40: return 3; default: return 0; } }
int swc(char x) { switch (x) { case 200: return 1; case '\xff': return 2; case -1: return 3; default: return 0; } }
int swsc(signed char x) { switch (x) { case -56: return 1; case 200: return 2; default: return 0; } }
int main(void) {
  P(A); P(B); P(C); P(D); P(E); P(F); P(G); P(H); P(I); P(J); P(K); P(L); P(M); P(N); P(O); P(Q); P(R); P(T); P(U); P(V); P(W); P(X); P(Y); P(Z);
  struct bf b; b.x = 15; P(b.x); b.x = 16; P(b.x);
  P(sw(-1)); P(sw(1)); P(sw(97)); P(sw(9)); P(sw(5)); P(swu(-1)); P(swu(1u << 31)); P(swu(1)); P(swl(-1)); P(swl(4294967295)); P(swl(1L << 40)); P(swl(0));
  P(swc(200)); P(swc(-1)); P(swc('\xff')); P(swsc(200)); P(swsc(-56)); P(swsc(1));
  return 0; }
