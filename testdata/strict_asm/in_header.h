#define NOP() __asm__ __volatile__ ("bork 0" \
	: : : "memory")

static inline void nop(void)
{
	NOP();
}
