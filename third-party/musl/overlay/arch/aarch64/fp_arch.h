/* gaston overlay for musl/arch/aarch64/fp_arch.h.
 *
 * The original defines fp_barrier[f] and fp_force_eval[f] as empty inline asm
 * statements that keep the optimizer from folding or dropping a value. With
 * none of them defined, src/internal/libm.h supplies the portable versions,
 * which do the same through a volatile object. */
