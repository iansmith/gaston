/* The asm statements of the packages that gaston builds: brotli, xxHash,
   coreutils' longlong.h, Mbed TLS and curl. */
#include <stdio.h>
typedef unsigned long u64;
typedef unsigned int u32;

/* brotli: c/common/platform.h */
static u64 rbit(u64 input)
{
	u64 output;
	__asm__("rbit %0, %1\n" : "=r"(output) : "r"(input));
	return output;
}

/* xxHash: XXH_mult32to64_add64 */
static u64 mult_add(u64 lhs, u64 rhs, u64 acc)
{
	u64 ret;
	__asm__("umaddl %x0, %w1, %w2, %x3" : "=r" (ret) : "r" (lhs), "r" (rhs), "r" (acc));
	return ret;
}

/* longlong.h */
#define add_ssaaaa(sh, sl, ah, al, bh, bl) \
	do { \
		if (__builtin_constant_p (bl) && ~(u64)(bl) <= (u64)(bl)) \
			__asm__ ("subs\t%1, %x4, %5\n\tadc\t%0, %x2, %x3" \
				: "=r" (sh), "=&r" (sl) \
				: "rZ" ((u64)(ah)), "rZ" ((u64)(bh)), "%r" ((u64)(al)), "rI" (-(u64)(bl)) : "cc"); \
		else \
			__asm__ ("adds\t%1, %x4, %5\n\tadc\t%0, %x2, %x3" \
				: "=r" (sh), "=&r" (sl) \
				: "rZ" ((u64)(ah)), "rZ" ((u64)(bh)), "%r" ((u64)(al)), "rI" ((u64)(bl)) : "cc"); \
	} while (0)
#define sub_ddmmss(sh, sl, ah, al, bh, bl) \
	do { \
		if (__builtin_constant_p (bl) && ~(u64)(bl) <= (u64)(bl)) \
			__asm__ ("adds\t%1, %x4, %5\n\tsbc\t%0, %x2, %x3" \
				: "=r,r" (sh), "=&r,&r" (sl) \
				: "rZ,rZ" ((u64)(ah)), "rZ,rZ" ((u64)(bh)), "r,Z" ((u64)(al)), "rI,r" (-(u64)(bl)) : "cc"); \
		else \
			__asm__ ("subs\t%1, %x4, %5\n\tsbc\t%0, %x2, %x3" \
				: "=r,r" (sh), "=&r,&r" (sl) \
				: "rZ,rZ" ((u64)(ah)), "rZ,rZ" ((u64)(bh)), "r,Z" ((u64)(al)), "rI,r" ((u64)(bl)) : "cc"); \
	} while (0)
#define umul_ppmm(ph, pl, m0, m1) \
	do { \
		u64 __m0 = (m0), __m1 = (m1); \
		__asm__ ("umulh\t%0, %1, %2" : "=r" (ph) : "r" (__m0), "r" (__m1)); \
		(pl) = __m0 * __m1; \
	} while (0)

static void longlong(u64 ah, u64 al, u64 bh, u64 bl)
{
	u64 h, l;
	add_ssaaaa(h, l, ah, al, bh, bl); printf("%lx %lx\n", h, l);
	sub_ddmmss(h, l, ah, al, bh, bl); printf("%lx %lx\n", h, l);
	add_ssaaaa(h, l, ah, al, 0, 1); printf("%lx %lx\n", h, l);
	add_ssaaaa(h, l, 0, al, 0, 4095); printf("%lx %lx\n", h, l);
	add_ssaaaa(h, l, ah, al, bh, -1UL); printf("%lx %lx\n", h, l);
	sub_ddmmss(h, l, ah, 0, 0, bl); printf("%lx %lx\n", h, l);
	sub_ddmmss(h, l, ah, al, 0, 1); printf("%lx %lx\n", h, l);
	sub_ddmmss(h, l, 0, 0, bh, 4097); printf("%lx %lx\n", h, l);
	/* the result over the operands */
	add_ssaaaa(ah, al, ah, al, bh, bl); printf("%lx %lx\n", ah, al);
	sub_ddmmss(ah, al, ah, al, bh, bl); printf("%lx %lx\n", ah, al);
	umul_ppmm(h, l, al, bl); printf("%lx %lx\n", h, l);
}

/* Mbed TLS: bn_mul.h */
#define MULADDC_X1_INIT \
	do { u64 muladdc_d = (u64) d, muladdc_s = (u64) s; __asm__(
#define MULADDC_X1_CORE \
	"ldr x4, [%x2], #8  \n\t" \
	"ldr x5, [%x1]      \n\t" \
	"mul x6, x4, %4     \n\t" \
	"umulh x7, x4, %4   \n\t" \
	"adds x5, x5, x6    \n\t" \
	"adc x7, x7, xzr    \n\t" \
	"adds x5, x5, %0    \n\t" \
	"adc %0, x7, xzr    \n\t" \
	"str x5, [%x1], #8  \n\t"
#define MULADDC_X1_STOP \
	: "+r" (c), "+r" (muladdc_d), "+r" (muladdc_s), "+m" (*(u64 (*)[16]) d) \
	: "r" (b), "m" (*(const u64 (*)[16]) s) \
	: "x4", "x5", "x6", "x7", "cc"); \
	d = (u64 *)muladdc_d; s = (const u64 *)muladdc_s; } while (0);

static u64 mla(u64 *d, const u64 *s, int n, u64 b)
{
	u64 c = 0;
	while (n >= 4) {
		MULADDC_X1_INIT
		MULADDC_X1_CORE MULADDC_X1_CORE MULADDC_X1_CORE MULADDC_X1_CORE
		MULADDC_X1_STOP
		n -= 4;
	}
	while (n--) {
		MULADDC_X1_INIT
		MULADDC_X1_CORE
		MULADDC_X1_STOP
	}
	return c;
}

/* constant_time_impl.h and constant_time.c */
static u32 get32(volatile const unsigned char *p)
{
	u32 r;
	__asm__ volatile ("ldr %w0, [%1]" : "=r" (r) : "r" (p) :);
	return r;
}

static u64 ct_bool(u64 x)
{
	u64 s;
	__asm__ volatile ("neg %x[s], %x[x]                               \n\t"
	                  "orr %x[x], %x[s], %x[x]                        \n\t"
	                  "asr %x[x], %x[x], 63                           \n\t"
	                  :
	                  [s] "=&r" (s),
	                  [x] "+&r" (x)
	                  :
	                  :
	                  );
	return x;
}

static u64 ct_if(u64 condition, u64 if1, u64 if0)
{
	__asm__ volatile ("and %x[if1], %x[if1], %x[condition]            \n\t"
	                  "mvn %x[condition], %x[condition]               \n\t"
	                  "and %x[condition], %x[condition], %x[if0]      \n\t"
	                  "orr %x[condition], %x[if1], %x[condition]"
	                  :
	                  [condition] "+&r" (condition),
	                  [if1] "+&r" (if1)
	                  :
	                  [if0] "r" (if0)
	                  :
	                  );
	return condition;
}

static u64 ct_lt(u64 x, u64 y)
{
	u64 s1;
	__asm__ volatile ("eor     %x[s1], %x[y], %x[x]                   \n\t"
	                  "sub     %x[x], %x[x], %x[y]                    \n\t"
	                  "bic     %x[x], %x[x], %x[s1]                   \n\t"
	                  "and     %x[s1], %x[s1], %x[y]                  \n\t"
	                  "orr     %x[s1], %x[x], %x[s1]                  \n\t"
	                  "asr     %x[x], %x[s1], 63"
	                  :
	                  [s1] "=&r" (s1),
	                  [x] "+&r" (x)
	                  :
	                  [y] "r" (y)
	                  :
	                  );
	return x;
}

int main(void)
{
	static const u64 v[] = { 0, 1, 2, 0x7fffffffffffffff, 0x8000000000000000, 0xfffffffffffffffe, 0xffffffffffffffff, 0x123456789abcdef };
	int n = sizeof v / sizeof v[0], i, j;

	for (i = 0; i < n; i++)
		printf("%lx %lx\n", rbit(v[i]), ct_bool(v[i]));
	for (i = 0; i < n; i++)
		for (j = 0; j < n; j++) {
			printf("%lx %lx %lx\n", mult_add(v[i], v[j], v[(i + j) % n]), ct_if(ct_bool(i & 1), v[i], v[j]), ct_lt(v[i], v[j]));
			longlong(v[i], v[j], v[j], v[(i * j) % n]);
		}
	for (j = 0; j < 3; j++) {
		u64 d[11] = { 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11 };
		u64 c = mla(d, v, 7 + j / 2, v[3 + 2 * j]);
		printf("%lx:", c);
		for (i = 0; i < 11; i++) printf(" %lx", d[i]);
		printf("\n");
	}
	printf("%x %x\n", get32((const unsigned char *)v + 9), get32((const unsigned char *)&v[7]));
	__asm__ volatile("yield" ::: "memory");
	puts("done");
	return 0;
}
