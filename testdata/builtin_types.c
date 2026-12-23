/* Builtins convert their arguments like calls; the overflow builtins work in
   the types of their operands and result. */
#include <stdint.h>
extern int printf(const char *fmt, ...);
#define P(x) printf("%ld\n", (long)(x))
double nop(); double nop(double x); double nop(double x) { return x / 2; }
double late(); int early(void) { return late(3.0) * 2; } double late(double x) { return x; }
int main(void) {
  int i; unsigned u; long l; unsigned long ul; short s; unsigned char uc; signed char sc; char c;
  P(__builtin_add_overflow(2147483647, 1, &i)); P(i); P(__builtin_add_overflow(2147483647, 1, &l)); P(l); P(__builtin_add_overflow(2147483647, 1, &u)); P(u);
  P(__builtin_add_overflow(-1, 0, &u)); P(u); P(__builtin_add_overflow(4294967295u, 1, &u)); P(u); P(__builtin_add_overflow(~0ul, 1, &ul)); P(ul); P(__builtin_add_overflow(~0ul, 1, &l)); P(l);
  P(__builtin_add_overflow(0x7fffffffffffffffl, 1l, &l)); P(l); P(__builtin_add_overflow(0x7fffffffffffffffl, 1l, &ul)); P(ul);
  P(__builtin_sub_overflow(0u, 1u, &u)); P(u); P(__builtin_sub_overflow(0u, 1u, &i)); P(i); P(__builtin_sub_overflow(3ul, 5ul, &l)); P(l); P(__builtin_sub_overflow(3ul, 5ul, &ul)); P(ul); P(__builtin_sub_overflow(-0x7fffffffffffffffl, 2l, &l)); P(l);
  P(__builtin_mul_overflow(65536, 65536, &i)); P(i); P(__builtin_mul_overflow(65536, 65536, &l)); P(l); P(__builtin_mul_overflow(~0ul, ~0ul, &ul)); P(ul); P(__builtin_mul_overflow(~0ul, ~0ul, &l)); P(l); P(__builtin_mul_overflow(1ul << 32, (1ul << 32) - 1, &ul)); P(ul);
  P(__builtin_mul_overflow(-3, 5, &ul)); P(ul); P(__builtin_mul_overflow(-3l, 5, &l)); P(l); P(__builtin_add_overflow(200, 100, &uc)); P(uc); P(__builtin_add_overflow(100, 27, &sc)); P(sc); P(__builtin_add_overflow(100, 28, &sc)); P(sc); P(__builtin_add_overflow(30000, 30000, &s)); P(s); P(__builtin_add_overflow(200, 55, &c)); P(c);
  i = -1; P(__builtin_clz(1)); P(__builtin_clz(i)); P(__builtin_clzl(i)); P(__builtin_popcount(i)); P(__builtin_popcountl(i)); P(__builtin_ctz(1ul << 40 | 8)); P(__builtin_popcount(0xffffffffffl)); P(__builtin_popcountll(0xffffffffffl));
  P(__builtin_ffs(0)); P(__builtin_ffs(i)); P(__builtin_ffs(1l << 40)); P(__builtin_ffsl(1l << 40)); P(__builtin_bswap16(0x12345)); P(__builtin_bswap32(i & 0xff)); P(__builtin_bswap64(1)); P(sizeof(__builtin_bswap16(1))); P(__builtin_bswap32(0x1ff00000000l) );
   P(__builtin_copysign(2, i)); P(__builtin_isnan(__builtin_nanf(""))); P(sizeof(__builtin_inff())); P(sizeof(__builtin_inf()));
  P(nop(3) * 10); P(early());
  return 0; }
