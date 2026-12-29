// What a compiler of C does not write and a linker for macOS reads all the
// same, for TestMacOSReadAssembly (macld_test.go). clang assembles it.
	.section __TEXT,__text,regular,pure_instructions
	.globl _code
	.p2align 2
_code:
	adrp x0, _data_b@PAGE
	add x0, x0, _data_b@PAGEOFF
	adrp x1, _data_b+0x1234@PAGE
	ldr x1, [x1, _data_b+0x1234@PAGEOFF]
	bl _far+16
	adrp x3, _got_one@GOTPAGE
	ldr x3, [x3, _got_one@GOTPAGEOFF]
	adrp x0, _tlv@TLVPPAGE
	ldr x0, [x0, _tlv@TLVPPAGEOFF]
	ret
	.alt_entry _inside
_inside:
	ret

	.section __DATA,__data
	.globl _data_a, _data_b
	.p2align 3
_data_a:
	.quad _data_b - _data_a
	.quad _data_b - _data_a + 24
	.long _data_a - _data_b
	.long _got_one@GOT - .
	.quad _got_one@GOT
	.quad _far - 5
_data_b:
	.quad Lunnamed
	.quad Lunnamed + 3
Lunnamed:
	.quad 7
	.no_dead_strip _kept
_kept:
	.quad 0
	.private_extern _hidden
_hidden:
	.quad 0
	.weak_definition _weak
	.globl _weak
_weak:
	.quad 0
	.weak_reference _maybe
	.quad _maybe
	.comm _tentative, 24, 4
	.set _number, 0x1234
	.globl _number

	.section __DATA,__mine
	.quad 1
	.zerofill __DATA,__bss,_zeros,64,4
	.linker_option "-lz"
	.linker_option "-framework", "CoreFoundation"
