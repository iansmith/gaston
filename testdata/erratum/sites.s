// The sequences of erratum 843419, one to a page, each a function
// long f(long *p). It returns *p plus the value that its last access loaded, or
// what that access stored plus one. main.c calls them and looks at their code.

	.macro row name, last
	.pushsection .rodata.names, "a"
9:	.asciz "\name"
	.popsection
	.pushsection .data.rel.sites, "aw"
	.xword 9b, f_\name, \last
	.popsection
	.endm

	.section .data.rel.sites, "aw"
	.balign 8
	.globl sites
sites:

	// begin name, offset in the page
	.macro begin name, off
	.balign 4096
	.fill \off/4, 4, 0xd503201f
f_\name:
	.endm

	// loadN name, offset, target, second instruction: the last is the Nth
	.macro load3 name, off, target, second:vararg
	begin \name, \off
	adrp x9, \target
	\second
8:	ldr x3, [x9, :lo12:\target]
	add x0, x2, x3
	ret
	row \name, 8b
	.endm

	.macro load4 name, off, target, second:vararg
	begin \name, \off
	adrp x9, \target
	\second
	add x2, x2, 100
8:	ldr x3, [x9, :lo12:\target]
	add x0, x2, x3
	ret
	row \name, 8b
	.endm

	.text
	load3 ff8_3_near, 0xff8, near, ldr x2, [x0]
	load3 ffc_3_near, 0xffc, near, ldr x2, [x0]
	load4 ff8_4_near, 0xff8, near, ldr x2, [x0]
	load4 ffc_4_near, 0xffc, near, ldr x2, [x0]
	load3 ff8_3_far, 0xff8, far, ldr x2, [x0]
	load3 ffc_3_far, 0xffc, far, ldr x2, [x0]
	load4 ff8_4_far, 0xff8, far, ldr x2, [x0]
	load4 ffc_4_far, 0xffc, far, ldr x2, [x0]

	// One earlier or later, and with a load of a pair, it is not the sequence.
	load3 ff4_3_far, 0xff4, far, ldr x2, [x0]
	load3 page_3_far, 0, far, ldr x2, [x0]
	load3 pair_far, 0xff8, far, ldp x2, x4, [x0]

	// The last access is a store.
	begin store_far, 0xffc
	adrp x9, stored
	ldr x2, [x0]
8:	str x2, [x9, :lo12:stored]
	add x9, x9, :lo12:stored
	ldr x0, [x9]
	add x0, x0, 1
	ret
	row store_far, 8b

	// It is the target of a branch from below, the second time round.
	begin loop_far, 0xff8
	adrp x9, far
	ldr x2, [x0]
	mov x0, 0
8:	ldr x3, [x9, :lo12:far]
	add x0, x0, x3
	subs x2, x2, 1
	b.ne 8b
	ret
	row loop_far, 8b

	// Data that looks like the sequence stays as it is.
	begin data, 0xff8
	.word 0x90000009, 0xf9400002
8:	.word 0xf9400123
	row data, 8b

	.balign 8
near:	.xword 1000

	// A section of its own, which has its own mapping symbols and begins
	// behind the data above.
	.section .text.other, "ax", @progbits
	load3 other_near, 0xff8, near, ldxr x2, [x0]
	load4 other_far, 0xffc, far, ldr x2, [x0]

	.section .data.rel.sites
	.xword 0
	.bss
	.space 0x200000
	.balign 8
	.globl far
far:	.space 8
stored:	.space 8

	.section .note.GNU-stack, "", @progbits
