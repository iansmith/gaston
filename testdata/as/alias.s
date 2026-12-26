	.section .text.f,"ax",@progbits
	.align	2
	.global	f
	.type	f, %function
f:
	bl	f
	bl	f.localalias
	adrp	x0, f.localalias
	add	x0, x0, :lo12:f.localalias+4
	b	early
	.size	f, .-f
	.set	f.localalias,f
	.set	early,f+4
	.data
	.xword	f.localalias, f
