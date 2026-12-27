	.text
f:
	.cfi_startproc
	stp x29, x30, [sp, -32]!
	.cfi_def_cfa_offset 32
	.cfi_offset 29, -32
	.cfi_offset 30, -24
	mov x29, sp
	.cfi_def_cfa_register 29
	.cfi_remember_state
	ldp x29, x30, [sp], 32
	.cfi_restore 30
	.cfi_restore 29
	.cfi_def_cfa 31, 0
	ret
	.cfi_restore_state
	nop
	.cfi_endproc
	.globl h
h:	.cfi_startproc
	nop
	.cfi_endproc
	.set K, 5
	mov x0, #K
	mov x1, #K2
	.set K2, 9
	add x0, x1, K2
	ldr x0, [x1, K2-1]
	.set K, 6
	mov x0, #K
	.quad K, K3
	.set K3, 1
	.set K3, 2
	.uleb128 2f-1f
1:	nop
2:	.sleb128 -300
	.p2align 2
	.set alias, f
	.globl alias
	bl alias
	.weak w
	bl w
	.weakref wr, wtarget
	bl wr
	.comm c1,8,8
	.lcomm lc1,8
	.local lc2
	.comm lc2,16,16
	.org 0x100
	.byte 'a, 'b', '\n
	.ascii "a\101\x41\n" "zz"
	.fill 3, 2, 0x1234
	.float 1.5
	.double 0.1, -0e10
	.section .foo,"axG",@progbits,grp,comdat
	nop
	.section .foo2,"a?",@progbits
	nop
	.section .foo,"axG",@progbits,grp2,comdat
	nop
	.section .note.GNU-stack,"",@progbits
	.ident "gaston test"
	.section bar,"awo",@progbits,.data
	.byte 1
