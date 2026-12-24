/* Hints, barriers, system registers, exclusive accesses, flags. */
#include <stdio.h>
#include <stdint.h>

static int cas(int *p, int old, int new)
{
	int seen, status;
	do {
		__asm__ volatile("ldaxr %w0, %2\n\tcmp %w0, %w3\n\tcsel %w1, %w4, %w0, eq\n\tstlxr %w1, %w1, %2"
		                 : "=&r"(seen), "=&r"(status), "+Q"(*p) : "r"(old), "r"(new) : "cc", "memory");
	} while (0);
	return seen;
}

static int min_max(int a, int b, int *max)
{
	int min;
	__asm__("cmp %w2, %w3\n\tcsel %w0, %w2, %w3, lt\n\tcsel %w1, %w2, %w3, gt"
	        : "=&r"(min), "=&r"(*max) : "r"(a), "r"(b) : "cc");
	return min;
}

/* The flags of one instruction reach the next, through instructions that
   leave them alone. */
static void add256(uint64_t *r, const uint64_t *a, const uint64_t *b)
{
	uint64_t x, y, carry;
	__asm__("ldp %0, %1, [%4]\n\tldr x9, [%5]\n\tldr x10, [%5, #8]\n\tadds %0, %0, x9\n\tadcs %1, %1, x10\n\tstp %0, %1, [%3]\n\t"
	        "ldp %0, %1, [%4, #16]\n\tldp x9, x10, [%5, #16]\n\tadcs %0, %0, x9\n\tadcs %1, %1, x10\n\tstp %0, %1, [%3, #16]\n\tcset %2, cs"
	        : "=&r"(x), "=&r"(y), "=&r"(carry) : "r"(r), "r"(a), "r"(b) : "x9", "x10", "cc", "memory");
	r[4] = carry;
}

int main(void)
{
	uint64_t t0, t1, freq, tp, fpcr;
	int v = 5, max;
	asm("nop");
	__asm__ __volatile__("yield");
	__asm__ volatile("dmb ish" ::: "memory");
	__asm__ volatile("dmb ishld\n\tdmb ishst\n\tdmb sy" : : : "memory");
	__asm__ volatile("dsb ish; isb" ::: "memory");
	__asm__ volatile("sev; wfe");
	__asm__ volatile("mrs %0, cntvct_el0" : "=r"(t0));
	__asm__ volatile("isb\n\tmrs %0, cntvct_el0" : "=r"(t1));
	__asm__ volatile("mrs %0, cntfrq_el0" : "=r"(freq));
	__asm__("mrs %0, tpidr_el0" : "=r"(tp));
	__asm__("mrs %0, fpcr" : "=r"(fpcr));
	(void)tp; /* zero in a program without thread-local objects */
	printf("%d %d %d\n", t1 >= t0, freq > 0, (int)fpcr);
	printf("%d %d", cas(&v, 5, 0), v);
	printf(" %d\n", cas(&v, 9, 0));
	printf("%d", min_max(-3, 4, &max)); printf(" %d", max);
	printf(" %d", min_max(7, -8, &max)); printf(" %d\n", max);
	{
		uint64_t a[4] = { ~0ul, ~0ul, ~0ul, 5 }, b[4] = { 1, 0, 0, ~0ul }, r[5];
		add256(r, a, b);
		printf("%lx %lx %lx %lx %lx\n", r[0], r[1], r[2], r[3], r[4]);
		b[0] = 0;
		add256(r, a, b);
		printf("%lx %lx %lx %lx %lx\n", r[0], r[1], r[2], r[3], r[4]);
	}
	return 0;
}
