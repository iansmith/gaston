/* A file as packages have them: names, conditions and macros of both kinds. */
#include "unit.h"
#ifndef __ASSEMBLER__
#error "not assembler"
#endif
#if defined(__aarch64__) && !defined(NOT_THIS) && VALUE == 3
# define REG(n) x##n
ENTRY(copy)
	// it isn't a string
	cbz	REG(2), 1f	/* nor's this */
0:	ldrb	w3, [REG(1)], #1; strb w3, [REG(0)], #1
	subs	REG(2), REG(2), #ONE
	b.ne	0b
1:	ret
END(copy)
#else
	this is no instruction, and doesn't matter
#endif
	.macro	push2 a, b
	stp	\a, \b, [sp, #-16]!
	.endm
	push2	REG(29), x30
	mov	x0, #VALUE	// VALUE
	#ifdef __ELF__
	.section .note.GNU-stack,"",%progbits
	#endif
