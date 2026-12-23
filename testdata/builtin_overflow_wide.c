int printf(const char *, ...);

static const long long vals[] = { 0, 1, -1, 2, 127, 255, 32767, 65535, 0x7fffffff, -0x7fffffff - 1, 0xffffffffLL,
	0x100000000LL, 0x7fffffffffffffffLL, -0x7fffffffffffffffLL - 1, 3037000500LL, 0x80000000LL };
#define N ((int)(sizeof vals / sizeof vals[0]))

typedef unsigned long ulong;
/* 128-bit operands and results: the exact result needs more than 128 bits. */
#define WIDE(name, atype, btype, rtype) \
	static void name##_##atype##_##btype##_##rtype(void) { \
		unsigned long sum = 0; int count = 0, pcount = 0; \
		for (int i = 0; i < N + 6; i++) \
			for (int j = 0; j < N + 6; j++) { \
				atype a = (atype)wide(i); btype b = (btype)wide(j); rtype r = 0; \
				int o = __builtin_##name(a, b, &r); \
				count += o; pcount += __builtin_##name##_p(a, b, r); \
				sum = sum * 31 + (unsigned long)r + (unsigned long)((u128)r >> 64) + o; \
			} \
		printf("%-22s %3d %3d %016lx\n", #name " " #atype " " #btype " " #rtype, count, pcount, sum); \
	}
typedef __int128 i128; typedef unsigned __int128 u128;
static i128 wide(int i) {
	static const int shifts[] = { 64, 100, 126, 127 };
	if (i < N)
		return vals[i];
	if (i < N + 4)
		return (i128)((u128)1 << shifts[i - N]);
	return i == N + 4 ? -((i128)1 << 100) : (i128)(~(u128)0 >> 1);
}
WIDE(add_overflow, i128, i128, i128) WIDE(add_overflow, u128, u128, u128) WIDE(add_overflow, i128, u128, i128) WIDE(add_overflow, i128, long, u128)
WIDE(add_overflow, u128, i128, long) WIDE(add_overflow, ulong, ulong, i128) WIDE(add_overflow, long, ulong, u128)
WIDE(sub_overflow, i128, i128, i128) WIDE(sub_overflow, u128, u128, u128) WIDE(sub_overflow, i128, u128, i128) WIDE(sub_overflow, i128, long, u128)
WIDE(sub_overflow, u128, i128, long) WIDE(sub_overflow, ulong, ulong, i128) WIDE(sub_overflow, long, ulong, u128)
WIDE(mul_overflow, i128, i128, i128) WIDE(mul_overflow, u128, u128, u128) WIDE(mul_overflow, i128, u128, i128) WIDE(mul_overflow, i128, long, u128)
WIDE(mul_overflow, u128, i128, long) WIDE(mul_overflow, ulong, ulong, i128) WIDE(mul_overflow, long, ulong, u128)

int main(void) {
	add_overflow_i128_i128_i128(); add_overflow_u128_u128_u128(); add_overflow_i128_u128_i128(); add_overflow_i128_long_u128();
	add_overflow_u128_i128_long(); add_overflow_ulong_ulong_i128(); add_overflow_long_ulong_u128();
	sub_overflow_i128_i128_i128(); sub_overflow_u128_u128_u128(); sub_overflow_i128_u128_i128(); sub_overflow_i128_long_u128();
	sub_overflow_u128_i128_long(); sub_overflow_ulong_ulong_i128(); sub_overflow_long_ulong_u128();
	mul_overflow_i128_i128_i128(); mul_overflow_u128_u128_u128(); mul_overflow_i128_u128_i128(); mul_overflow_i128_long_u128();
	mul_overflow_u128_i128_long(); mul_overflow_ulong_ulong_i128(); mul_overflow_long_ulong_u128();
	return 0;
}
