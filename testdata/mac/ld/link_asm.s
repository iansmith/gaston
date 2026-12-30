// What a C file does not say, for the program of link_main.c: the distance
// between two symbols in data, which an object file writes as two
// relocations (ARM64_RELOC_SUBTRACTOR and ARM64_RELOC_UNSIGNED), and a
// distance to an entry of the table of addresses (ARM64_RELOC_POINTER_TO_GOT).
// The symbols of a distance are in two sections, or the assembler would
// compute it itself; what the functions return does not depend on where a
// linker puts anything.
	.section __TEXT,__text,regular,pure_instructions
	.globl	_asm_distance
	.p2align 2
_asm_distance:
	adrp	x10, _asm_distance@PAGE
	add	x10, x10, _asm_distance@PAGEOFF
	// From this function to _second, and 2: with the address of the
	// function, 2 more than the address of _second.
	adrp	x8, _distance@PAGE
	ldr	x9, [x8, _distance@PAGEOFF]
	add	x9, x9, x10
	adrp	x11, _second@PAGE
	add	x11, x11, _second@PAGEOFF
	sub	x0, x9, x11
	// From this function to _first, in 4 bytes: what is at _first is 21.
	adrp	x8, _short_distance@PAGE
	ldrsw	x9, [x8, _short_distance@PAGEOFF]
	add	x9, x9, x10
	ldr	w9, [x9]
	add	x0, x0, x9
	ret

	.globl	_asm_through_got
	.p2align 2
_asm_through_got:
	// The place of the entry is this word's own address and what it
	// holds; the entry holds the address of _first.
	adrp	x8, _to_got@PAGE
	add	x8, x8, _to_got@PAGEOFF
	ldrsw	x9, [x8]
	add	x8, x8, x9
	ldr	x8, [x8]
	ldr	w0, [x8]
	ret

	.section __DATA,__data
	.globl	_first
	.p2align 3
_first:
	.long	21
	.space	36
	.globl	_second
_second:
	.long	2
	.p2align 3
_distance:
	.quad	_second - _asm_distance + 2
_short_distance:
	.long	_first - _asm_distance
	.p2align 2
_to_got:
	.long	_first@GOT - .
