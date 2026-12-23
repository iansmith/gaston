/* gaston overlay for musl/arch/aarch64/crt_arch.h.
 *
 * The original is a file-scope asm definition of _start, which clears the
 * frame pointer and link register, aligns the stack and branches to _start_c
 * with the initial stack pointer. The linker emits that shim in musl mode
 * (muslprims.go), so nothing is needed here. */
