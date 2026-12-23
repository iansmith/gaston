/* Calls the operations of lse_mix_ops.c on tables of values. The test links
   the two files as compiled by gaston and by gcc in every combination. */
#include <stdio.h>

#define OPS(T, n) \
	T add##n(T *p, T v); T sub##n(T *p, T v); T and##n(T *p, T v); T or##n(T *p, T v); \
	T xor##n(T *p, T v); T nand##n(T *p, T v); T swap##n(T *p, T v); int cas##n(T *p, T *e, T v); \
	T sync_add##n(T *p, T v); T sync_and##n(T *p, T v); T sync_or##n(T *p, T v); \
	T sync_xor##n(T *p, T v); T sync_cas##n(T *p, T e, T v); T sync_set##n(T *p, T v);
OPS(signed char, 1)
OPS(short, 2)
OPS(int, 4)
OPS(long, 8)

static const long values[] = {
	0, 1, -1, 2, 0x7f, 0x80, 0xff, -0x80, 0x7fff, 0x8000, -0x8000, 0xffff,
	0x7fffffff, 0x80000000, -0x80000000L, 0x123456789abcdef, -0x7fffffffffffffffL - 1,
	0x5a5a5a5a5a5a5a5a,
};
#define N (sizeof values / sizeof values[0])

#define RUN(T, n) \
	for (i = 0; i < N; i++) \
		for (j = 0; j < N; j++) { \
			T x = (T)values[i], v = (T)values[j], e, r; \
			int ok; \
			r = add##n(&x, v); sum = sum * 31 + r; sum = sum * 31 + x; \
			r = sub##n(&x, v); sum = sum * 31 + r; sum = sum * 31 + x; \
			r = and##n(&x, v); sum = sum * 31 + r; sum = sum * 31 + x; \
			r = or##n(&x, v); sum = sum * 31 + r; sum = sum * 31 + x; \
			r = xor##n(&x, v); sum = sum * 31 + r; sum = sum * 31 + x; \
			r = nand##n(&x, v); sum = sum * 31 + r; sum = sum * 31 + x; \
			r = swap##n(&x, v); sum = sum * 31 + r; sum = sum * 31 + x; \
			e = (T)values[i]; ok = cas##n(&x, &e, 3); sum = sum * 31 + ok; sum = sum * 31 + e; sum = sum * 31 + x; \
			e = x; ok = cas##n(&x, &e, (T)values[i]); sum = sum * 31 + ok; sum = sum * 31 + e; sum = sum * 31 + x; \
			r = sync_add##n(&x, v); sum = sum * 31 + r; sum = sum * 31 + x; \
			r = sync_and##n(&x, v); sum = sum * 31 + r; sum = sum * 31 + x; \
			r = sync_or##n(&x, v); sum = sum * 31 + r; sum = sum * 31 + x; \
			r = sync_xor##n(&x, v); sum = sum * 31 + r; sum = sum * 31 + x; \
			r = sync_cas##n(&x, x, v); sum = sum * 31 + r; sum = sum * 31 + x; \
			r = sync_cas##n(&x, (T)(x + 1), 5); sum = sum * 31 + r; sum = sum * 31 + x; \
			r = sync_set##n(&x, (T)values[i]); sum = sum * 31 + r; sum = sum * 31 + x; \
		} \
	printf("%d bytes: %016lx\n", n, sum);

int main(void)
{
	unsigned long i, j, sum = 0;
	RUN(signed char, 1)
	RUN(short, 2)
	RUN(int, 4)
	RUN(long, 8)
	return 0;
}
