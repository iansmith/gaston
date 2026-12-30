; A file of assembly for macOS (TestMacOSAsmRuns): one of each way to take an
; address, the sections of a program, and what the directives say of symbols.
	.section __TEXT,__text,regular,pure_instructions
	.build_version macos, 13, 0

; long from_file(long x): x + c_value + 2 * 3, with c_value through the table
; of addresses and c_twice called.
	.globl _from_file
	.p2align 2
_from_file:
	stp x29, x30, [sp, #-32]!
	mov x29, sp
	str x19, [sp, #16]
	adrp x8, _c_value@GOTPAGE
	ldr x8, [x8, _c_value@GOTPAGEOFF]
	ldr x8, [x8]
	add x19, x0, x8
	mov x0, #3
	bl _c_twice
	add x0, x0, x19
	ldr x19, [sp, #16]
	ldp x29, x30, [sp], #32
	ret

; const char *text_of(void): a string of the section of strings.
	.globl _text_of
	.p2align 2
_text_of:
Lpage:	adrp x0, Ltext@PAGE
Loff:	add x0, x0, Ltext@PAGEOFF
	.loh AdrpAdd Lpage, Loff
	ret

; long table_sum(void): the sum of a table of this file, whose last entry
; is the distance of two labels.
	.globl _table_sum
	.p2align 2
_table_sum:
	adrp x8, Ltable@PAGE
	add x8, x8, Ltable@PAGEOFF
	mov x0, #0
	mov x9, #(Ltable_end - Ltable) / 8
1:	ldr x10, [x8], #8
	add x0, x0, x10
	subs x9, x9, #1
	b.ne 1b
	ret

; long weak_default(void): a weak definition, which no other file replaces.
	.globl _weak_default
	.weak_definition _weak_default
	.p2align 2
_weak_default:
	ldr x0, =0x1122334455
	lsr x0, x0, #32
	ret
	.ltorg

; double half(double): with a constant of the section of 8-byte literals.
	.globl _half
	.p2align 2
_half:
	adrp x8, Lhalf@PAGE
	ldr d1, [x8, Lhalf@PAGEOFF]
	fmul d0, d0, d1
	ret

; long tls_next(void): a thread-local variable of this file, counted up.
	.globl _tls_next
	.p2align 2
_tls_next:
	stp x29, x30, [sp, #-16]!
	mov x29, sp
	adrp x0, _tls_count@TLVPPAGE
	ldr x0, [x0, _tls_count@TLVPPAGEOFF]
	ldr x8, [x0]
	blr x8
	ldr x8, [x0]
	add x8, x8, #1
	str x8, [x0]
	mov x0, x8
	ldp x29, x30, [sp], #16
	ret

; long weak_pick(void): run_main.c has a weak one, and this is the one that a
; linker takes.
	.globl _weak_pick
	.p2align 2
_weak_pick:
	mov x0, #2
	ret

	.section __TEXT,__cstring,cstring_literals
Ltext:	.asciz "a string of the assembly"

	.section __TEXT,__literal8,8byte_literals
	.p2align 3
Lhalf:	.double 0.5

	.section __DATA,__const
	.p2align 3
Ltable:	.quad 1, 2, 3
	.quad Ltable_end - Ltable
Ltable_end:

; A variable in a section of the program's own.
	.section __DATA,__counters
	.globl _asm_counter
	.p2align 3
_asm_counter:
	.quad 77

; The thread-local variable: its descriptor, and what each thread begins with.
	.section __DATA,__thread_data,thread_local_regular
	.p2align 3
_tls_count$tlv$init:
	.quad 10

	.section __DATA,__thread_vars,thread_local_variables
_tls_count:
	.quad __tlv_bootstrap
	.quad 0
	.quad _tls_count$tlv$init

	.subsections_via_symbols
