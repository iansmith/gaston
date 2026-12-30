/* A file of assembly that is preprocessed (TestMacOSAsmRuns): the macros of
   the target choose what is assembled, and a macro of the assembler with
   arguments by number writes the instructions. */
#if !defined(__APPLE__) || !defined(__arm64__)
#error "this is assembly for macOS on arm64"
#endif
#define ENTRY(name) .globl _##name %% .p2align 2 %% _##name:

	.text
	.macro scaled
	add $0, $0, $1, lsl #$2
	.endmacro

// long from_cpp(long x): x + 4 * x + 8 * x
ENTRY(from_cpp)
	mov x8, x0
	scaled x0, x8, 2
	scaled x0, x8, 3
	ret
	.subsections_via_symbols
