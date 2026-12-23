/* Hybrid mode only: the arch primitives that gaston-compiled musl objects call
 * and that gaston's linker emits in musl mode (muslprims.go), for links done by
 * GNU ld. The gcc reference objects inline these, so nothing clashes. The
 * routines of musl's .s files and of src/math/aarch64 are not here: hybrid mode
 * takes those objects from the reference. TestShimDefinesOverlayPrimitives keeps this file in step
 * with the overlay headers. */

	.macro func name
	.text
	.global \name
	.type \name, %function
\name:
	.endm

	.macro end name
	.size \name, .-\name
	.endm

func __syscall0
	mov x8, x0
	svc #0
	ret
end __syscall0

func __syscall1
	mov x8, x0
	mov x0, x1
	svc #0
	ret
end __syscall1

func __syscall2
	mov x8, x0
	mov x0, x1
	mov x1, x2
	svc #0
	ret
end __syscall2

func __syscall3
	mov x8, x0
	mov x0, x1
	mov x1, x2
	mov x2, x3
	svc #0
	ret
end __syscall3

func __syscall4
	mov x8, x0
	mov x0, x1
	mov x1, x2
	mov x2, x3
	mov x3, x4
	svc #0
	ret
end __syscall4

func __syscall5
	mov x8, x0
	mov x0, x1
	mov x1, x2
	mov x2, x3
	mov x3, x4
	mov x4, x5
	svc #0
	ret
end __syscall5

func __syscall6
	mov x8, x0
	mov x0, x1
	mov x1, x2
	mov x2, x3
	mov x3, x4
	mov x4, x5
	mov x5, x6
	svc #0
	ret
end __syscall6

func a_cas
1:	ldaxr w8, [x0]
	cmp w8, w1
	b.ne 2f
	stlxr w9, w2, [x0]
	cbnz w9, 1b
	sxtw x0, w8
	ret
2:	dmb ish
	sxtw x0, w8
	ret
end a_cas

func a_cas_p
1:	ldaxr x8, [x0]
	cmp x8, x1
	b.ne 2f
	stlxr w9, x2, [x0]
	cbnz w9, 1b
	mov x0, x8
	ret
2:	dmb ish
	mov x0, x8
	ret
end a_cas_p

func a_swap
1:	ldaxr w8, [x0]
	mov w9, w1
	stlxr w16, w9, [x0]
	cbnz w16, 1b
	sxtw x0, w8
	ret
end a_swap

func a_fetch_add
1:	ldaxr w8, [x0]
	add w9, w8, w1
	stlxr w16, w9, [x0]
	cbnz w16, 1b
	sxtw x0, w8
	ret
end a_fetch_add

func a_fetch_and
1:	ldaxr w8, [x0]
	and w9, w8, w1
	stlxr w16, w9, [x0]
	cbnz w16, 1b
	sxtw x0, w8
	ret
end a_fetch_and

func a_fetch_or
1:	ldaxr w8, [x0]
	orr w9, w8, w1
	stlxr w16, w9, [x0]
	cbnz w16, 1b
	sxtw x0, w8
	ret
end a_fetch_or

func a_and_64
1:	ldaxr x8, [x0]
	and x9, x8, x1
	stlxr w16, x9, [x0]
	cbnz w16, 1b
	ret
end a_and_64

func a_or_64
1:	ldaxr x8, [x0]
	orr x9, x8, x1
	stlxr w16, x9, [x0]
	cbnz w16, 1b
	ret
end a_or_64

func a_barrier
	dmb ish
	ret
end a_barrier

func a_ctz_64
	rbit x0, x0
	clz x0, x0
	ret
end a_ctz_64

func a_clz_64
	clz x0, x0
	ret
end a_clz_64

func __get_tp
	mrs x0, tpidr_el0
	ret
end __get_tp

	.section .note.GNU-stack, "", %progbits
