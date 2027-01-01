/* A debugger steps through this file (asmdebug_test.go has the lines that it
   stops at). */
#ifdef __APPLE__
#define NAME(x) _##x
#define FUNCTION(x) .globl NAME(x)
#define END(x)
#else
#define NAME(x) x
#define FUNCTION(x) .globl x ; .type x, %function
#define END(x) .size x, .-x
#endif
#define TWO 2

	.macro twice r
	add \r, \r, \r
	lsl \r, \r, #TWO
	.endm

	.text
	.p2align 2
FUNCTION(add)
NAME(add):
	add w0, w0, w1
	sub w0, w0, #1
	ret
END(add)

FUNCTION(main)
NAME(main):
	stp x29, x30, [sp, #-16]!
	mov x29, sp
	mov w0, #2
	twice w0
	.rept 2
	add w0, w0, #1

	sub w0, w0, #3
	.endr
	.irp n, 1, 20
	mov w1, #\n
	add w0, w0, w1
	.endr
	bl NAME(add)
#include "asm.h"
	sub w0, w0, #53
	ldp x29, x30, [sp], #16
	ret
END(main)
