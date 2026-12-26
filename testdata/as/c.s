	.text
loc:	adrp x0, :got:loc
	ldr x0, [x0, :got_lo12:loc]
	adrp x0, :got:.Ld
	ldr x0, [x0, :got_lo12:.Ld]
	adrp x1, :gottprel:t
	ldr x1, [x1, :gottprel_lo12:t]
	add x1, x1, :tprel_hi12:.Lt
	add x1, x1, :tprel_lo12_nc:.Lt+4
	movz x1, #:tprel_g1:t
	movk x1, #:tprel_g0_nc:t
	adrp x0, :tlsdesc:t
	ldr x1, [x0, :tlsdesc_lo12:t]
	add x0, x0, :tlsdesc_lo12:t
	.tlsdesccall t
	blr x1
	adrp x0, :tlsgd:t
	add x0, x0, :tlsgd_lo12:t
	movz x0, #:abs_g3:und
	movk x0, #:abs_g2_nc:und
	movk x0, #:abs_g1_nc:und
	movk x0, #:abs_g0_nc:und
	movn x0, #:abs_g0_s:und
	adrp x0, :pg_hi21_nc:und
	ldr x0, :got:und
	.weakref a1, undef1
	.globl nev
	.weak nev2
	.hidden nev3
	.type nev4, %function
	.size nev5, 4
	.globl nev6
	.hidden nev6
	.set nev7, nev8
	.set nev9, loc+4
	.quad nev7, nev9, nev10-nev11
	.set nev10, 5
	.set nev11, 3
	.p2align 3
	b 8+loc
	ldr x0, =.Ld+3
	ldr x0, =.Ld+3
	ldr w0, =9
	b loc
	.ltorg
	nop
	ldr x0, =1
	.section .tdata,"awT",@progbits
	.quad 0
t:	.word 1
.Lt:	.word 2
	.data
.Ld:	.word 0
	.quad .Lt, t
	.section .bss.x,"aw",@nobits
	.skip 3
b1:	.byte 0
	.section .my_info,"",@progbits
	.word .Ld
	.section nn
	.byte 1
