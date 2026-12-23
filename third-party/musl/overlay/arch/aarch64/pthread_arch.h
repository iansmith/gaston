/* gaston overlay for musl/arch/aarch64/pthread_arch.h.
 *
 * The original reads tpidr_el0 with inline asm. Here __get_tp is an extern
 * function whose body the linker emits in musl mode (muslprims.go). */

uintptr_t __get_tp(void);

#define TLS_ABOVE_TP
#define GAP_ABOVE_TP 16

#define MC_PC pc
