int printf(const char *, ...);

/* The typed forms convert their operands to the type first. */
static const long long vals[] = { 0, 1, -1, 2, 127, 255, 32767, 65535, 0x7fffffff, -0x7fffffff - 1, 0xffffffffLL,
	0x100000000LL, 0x7fffffffffffffffLL, -0x7fffffffffffffffLL - 1, 3037000500LL, 0x80000000LL };
#define N ((int)(sizeof vals / sizeof vals[0]))
#define TYPED(name, type) \
	static void name(void) { \
		unsigned long sum = 0; int count = 0; \
		for (int i = 0; i < N; i++) \
			for (int j = 0; j < N; j++) { \
				type r = 0; \
				int o = __builtin_##name(vals[i], vals[j], &r); \
				count += o; sum = sum * 31 + (unsigned long)r + o; \
			} \
		printf("%-22s %3d %016lx\n", #name, count, sum); \
	}
TYPED(sadd_overflow, int) TYPED(saddl_overflow, long) TYPED(saddll_overflow, long long)
TYPED(uadd_overflow, unsigned) TYPED(uaddl_overflow, unsigned long) TYPED(uaddll_overflow, unsigned long long)
TYPED(ssub_overflow, int) TYPED(ssubl_overflow, long) TYPED(ssubll_overflow, long long)
TYPED(usub_overflow, unsigned) TYPED(usubl_overflow, unsigned long) TYPED(usubll_overflow, unsigned long long)
TYPED(smul_overflow, int) TYPED(smull_overflow, long) TYPED(smulll_overflow, long long)
TYPED(umul_overflow, unsigned) TYPED(umull_overflow, unsigned long) TYPED(umulll_overflow, unsigned long long)

/* The predicates: the type of the third argument, which may be a bit-field. */
struct b { int f : 5; unsigned u : 3; } bv;
enum { E1 = __builtin_add_overflow_p(7, 8, bv.f), E2 = __builtin_add_overflow_p(7, 9, bv.f), E3 = __builtin_add_overflow_p(7, 1, bv.u),
	E4 = __builtin_sub_overflow_p(0, 1, bv.u), E5 = __builtin_mul_overflow_p(0x7fffffff, 2, 0), E6 = __builtin_mul_overflow_p(0x7fffffff, 2, 0u),
	E7 = __builtin_mul_overflow_p(0xffffffffu, 0x100000001, 0ul), E8 = __builtin_mul_overflow_p(0xffffffffu, 0x100000002, 0ul),
	E9 = __builtin_sub_overflow_p(-0x7fffffffffffffff - 1, 1, 0L), E10 = __builtin_add_overflow_p(0xffffffffffffffffu, 1, (__int128)0),
	E11 = __builtin_mul_overflow_p(0xffffffffffffffffu, 0xffffffffffffffffu, (__int128)0),
	E12 = __builtin_mul_overflow_p(0xffffffffffffffffu, 0xffffffffffffffffu, (unsigned __int128)0) };
#define PRED(name, type) \
	static void name##_##type(void) { \
		int count = 0; \
		for (int i = 0; i < N; i++) \
			for (int j = 0; j < N; j++) \
				count += __builtin_##name(vals[i], vals[j], (type)0); \
		printf("%-22s %3d\n", #name " " #type, count); \
	}
typedef signed char schar; typedef unsigned char uchar; typedef unsigned long ulong; typedef unsigned uint;
PRED(add_overflow_p, schar) PRED(add_overflow_p, uchar) PRED(add_overflow_p, int) PRED(add_overflow_p, uint) PRED(add_overflow_p, long) PRED(add_overflow_p, ulong)
PRED(sub_overflow_p, schar) PRED(sub_overflow_p, uchar) PRED(sub_overflow_p, int) PRED(sub_overflow_p, uint) PRED(sub_overflow_p, long) PRED(sub_overflow_p, ulong)
PRED(mul_overflow_p, schar) PRED(mul_overflow_p, uchar) PRED(mul_overflow_p, int) PRED(mul_overflow_p, uint) PRED(mul_overflow_p, long) PRED(mul_overflow_p, ulong)

int main(void) {
	int a = 1, b = 2, r, i = 0; volatile int x = 7, y = 9;
	sadd_overflow(); saddl_overflow(); saddll_overflow(); uadd_overflow(); uaddl_overflow(); uaddll_overflow();
	ssub_overflow(); ssubl_overflow(); ssubll_overflow(); usub_overflow(); usubl_overflow(); usubll_overflow();
	smul_overflow(); smull_overflow(); smulll_overflow(); umul_overflow(); umull_overflow(); umulll_overflow();

	printf("%d %d %d %d %d %d %d %d %d %d %d %d\n", E1, E2, E3, E4, E5, E6, E7, E8, E9, E10, E11, E12);
	add_overflow_p_schar(); add_overflow_p_uchar(); add_overflow_p_int(); add_overflow_p_uint(); add_overflow_p_long(); add_overflow_p_ulong();
	sub_overflow_p_schar(); sub_overflow_p_uchar(); sub_overflow_p_int(); sub_overflow_p_uint(); sub_overflow_p_long(); sub_overflow_p_ulong();
	mul_overflow_p_schar(); mul_overflow_p_uchar(); mul_overflow_p_int(); mul_overflow_p_uint(); mul_overflow_p_long(); mul_overflow_p_ulong();
	printf("%d %d %d %d\n", __builtin_add_overflow_p(x, y - 1, bv.f), __builtin_add_overflow_p(x, y, bv.f), __builtin_add_overflow_p(x, 1, bv.u),
		__builtin_sub_overflow_p(x, y, bv.u));
	printf("%d", __builtin_mul_overflow_p(x, y, (signed char)i++)); printf(" %d\n", i);
	printf("%d", __builtin_mul_overflow_p(x, y * 3, (signed char)i++)); printf(" %d\n", i);

	/* the result is a _Bool */
	printf("%d %d %d\n", (int)sizeof(__builtin_add_overflow(a, b, &r)), (int)sizeof(__builtin_sadd_overflow(a, b, &r)),
		(int)sizeof(__builtin_add_overflow_p(a, b, r)));
	printf("%d\n", _Generic(__builtin_mul_overflow(a, b, &r), _Bool: 1, int: 2, default: 3));
	return 0;
}
