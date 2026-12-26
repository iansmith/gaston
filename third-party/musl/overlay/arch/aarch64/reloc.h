/* gaston overlay for musl/arch/aarch64/reloc.h.
 *
 * The names of the relocations are the original's. Its CRTJMP, which sets the
 * stack pointer and jumps to the program's entry point, is an asm statement;
 * here it is a function that gaston's linker emits (ldsoprims.go). */
#define LDSO_ARCH "aarch64"

#define NO_LEGACY_INITFINI

#define TPOFF_K 0

#define REL_SYMBOLIC    R_AARCH64_ABS64
#define REL_GOT         R_AARCH64_GLOB_DAT
#define REL_PLT         R_AARCH64_JUMP_SLOT
#define REL_RELATIVE    R_AARCH64_RELATIVE
#define REL_COPY        R_AARCH64_COPY
#define REL_DTPMOD      R_AARCH64_TLS_DTPMOD64
#define REL_DTPOFF      R_AARCH64_TLS_DTPREL64
#define REL_TPOFF       R_AARCH64_TLS_TPREL64
#define REL_TLSDESC     R_AARCH64_TLSDESC

hidden _Noreturn void __crtjmp(void *pc, void *sp);
#define CRTJMP(pc,sp) __crtjmp((void *)(pc), (void *)(sp))
