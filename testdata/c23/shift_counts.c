// Shift counts of the width and more, and constants that are no integer
// constant expressions.
int printf(const char *, ...);
unsigned long strlen(const char *);
int a = 1 << 32, b = 1 >> 40, c = -1 >> 40, d = 3 << 33; long e = 1L << 64, f = -5L >> 70; unsigned g = 7u >> 32, h = 7u << 35; unsigned long i = 5ul << 65; int j = 1 << 256, k = -1 >> 64, l = 1 >> 1000; __int128 m = (__int128)1 << 128, n = (__int128)-7 >> 200; int o = 1, p = 3, q = -1 >> ((__int128)1 << 100); unsigned r = 0x80000000u >> 32; unsigned long s = -1ul >> 64;
enum { A = strlen("abc"), B = __builtin_strchr("ab", 'c') == 0, C = (1 << 40) + 2, D = (int)(1.5 + 2) };
struct s { unsigned x : strlen("abc"); } t = { -1 };
int u[] = { [strlen("ab")] = 5, [3 ... (int)(1.5 * 4)] = 7 };
int sw(int x) { switch (x) { case strlen("abcd"): return 1; case (1 << 33) + 5: return 2; } return 0; }
int main(void) {
  printf("%d %d %d %d %ld %ld %u %u %lu %d %d %d %d %d %d %d %d %u %lu\n", a, b, c, d, e, f, g, h, i, j, k, l, m == 0, n == -1, o, p, q, r, s);
  printf("%d %d %d %d %u %d %d\n", A, B, C, D, t.x, (int)(sizeof u / sizeof *u), u[6]);
  printf("%d %d %d\n", sw(4), sw(5), sw(6));
  int v = 1 << 32, w = -1 >> 33; long y = 1L << 64; printf("%d %d %ld\n", v, w, y);
  return 0;
}
