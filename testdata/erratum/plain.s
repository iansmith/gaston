// One site, in an object whose mapping symbols the test takes away.
	.text
	.balign 4096
	.fill 0xff8/4, 4, 0xd503201f
f:	adrp x9, value
	ldr x2, [x0]
8:	ldr x3, [x9, :lo12:value]
	add x0, x2, x3
	ret
	.balign 8
value:	.xword 1000

	.data
	.balign 8
	.globl sites
sites:	.xword name, f, 8b, 0
	.globl far
far:	.xword 0
name:	.asciz "no_symbols"
	.section .note.GNU-stack, "", @progbits
