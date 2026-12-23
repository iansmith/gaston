/* Hybrid mode only: the _start that gaston's linker emits in musl mode
 * (muslprims.go), for a program that uses gaston's crt1.o and GNU ld. */
	.text
	.global _start
	.type _start, %function
_start:
	mov x29, #0
	mov x30, #0
	mov x0, sp
	and sp, x0, #-16
	b _start_c
	.size _start, .-_start
	.section .note.GNU-stack, "", %progbits
