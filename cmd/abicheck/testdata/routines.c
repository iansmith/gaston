/* Uses the routines that the linker supplies. */
long double a, b; _Complex long double c, d; float f; double g; _Float16 h; __int128 i; unsigned __int128 u; int s; unsigned us; long l; unsigned long ul;
long double quads(void)
{
	a = a + b; a = a - b; a = a * b; a = a / b; c = c * d; c = c / d; a = -a;
	s = a < b; s += a <= b; s += a > b; s += a >= b; s += a == b; s += a != b; s += __builtin_isunordered(a, b);
	f = a; g = a; h = a; i = a; u = a; s += a; us = a; l = a; ul = a;
	a = f; b = g; a += h; a += i; a += u; a += s; a += us; a += l; a += ul;
	return __builtin_powil(a, 3);
}
#define EACH(T, v, m) \
T v; T m##_ops(T x) { T e = 1; x += __atomic_fetch_add(&v, x, m); x += __atomic_fetch_and(&v, x, m); x += __atomic_fetch_or(&v, x, m); \
	x += __atomic_fetch_xor(&v, x, m); x += __atomic_fetch_sub(&v, x, m); x += __atomic_exchange_n(&v, x, m); \
	x += __atomic_compare_exchange_n(&v, &e, x, 0, m, __ATOMIC_RELAXED); x += __sync_val_compare_and_swap(&v, 1, 2); x += __sync_lock_test_and_set(&v, 3); return x; }
EACH(unsigned char, v1, __ATOMIC_RELAXED)
EACH(unsigned short, v2, __ATOMIC_ACQUIRE)
EACH(unsigned, v4, __ATOMIC_RELEASE)
EACH(unsigned long, v8, __ATOMIC_SEQ_CST)
void lines(char *p, char *q) { __builtin___clear_cache(p, q); }
#ifdef ALL
#define R(n) extern char n[]; void *use_##n = n;
#define O(op, n) R(__aarch64_##op##n##_relax) R(__aarch64_##op##n##_acq) R(__aarch64_##op##n##_rel) R(__aarch64_##op##n##_acq_rel) R(__aarch64_##op##n##_sync)
#define S(op) O(op, 1) O(op, 2) O(op, 4) O(op, 8)
S(cas) S(swp) S(ldadd) S(ldclr) S(ldeor) S(ldset) O(cas, 16)
#endif
int main(void) { return (int)quads(); }
