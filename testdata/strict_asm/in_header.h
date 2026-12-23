#define NOP() __asm__ __volatile__ ("nop" \
	: : : "memory")

static inline void nop(void)
{
	NOP();
}
