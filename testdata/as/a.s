	.text
	.globl g
	.type g,%function
g:	nop
	b g
	b l
	bl g
	b.eq g
	cbz x0, l
	adr x0, g
	adr x0, l
	adrp x0, l
	add x0, x0, :lo12:l
	adrp x0, .Lx
	add x0, x0, :lo12:.Lx
	ldr x0, =0x123456789abc
	ldr w1, =7
	ldr x1, =g
	ldr w2, =0x12345678
	ldr q0, =0x112233445566778899aabbccddeeff00
	ldr x5, l
	b und
	tbz x0, 3, und
	b.ne und+8
l:	ret
	.p2align 4
	.byte 1
	.p2align 3
	nop
	.size g, .-g
	.data
	.p2align 3
.Lx:	.quad g, l, und, .Lx, .Lx+4, l-.
	.word l-., 5, und
	.byte 5
	.section .rodata
	.word 1
	.p2align 3
	.word 2
	.bss
	.zero 8
	.section foo,"ax",@progbits
	nop
	.p2align 5
	.word l-g
	b l
	.section .rodata.str1.8,"aMS",@progbits,1
	.string "hi"
.LS:	.string "yo"
ls2:	.string "yz"
	.text
	adrp x0, .LS
	adrp x0, ls2
	add x0,x0,:lo12:ls2+1
