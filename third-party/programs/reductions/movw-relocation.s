// gaston: same-as-gcc; gcc: status 42
// An object of another compiler that builds an absolute address in a register
// 16 bits at a time: TinyCC does that for every object and function it names.
//
//   gcc -c movw-relocation.s && gcc -static -o prog movw-relocation.o && ./prog
// exits with status 42.
//
//   gaston -musl -link -o prog crt1.o movw-relocation.o libmusl.a
// stopped with: unsupported relocation type R_AARCH64_MOVW_UABS_G0_NC against
// a section symbol in .rela.text. Fixed on this branch: the linker applies
// R_AARCH64_MOVW_UABS_G0 to G3, with and without the overflow check.
.globl main
.data
value:	.word 42
.text
main:	movz x1, #:abs_g0_nc:value
	movk x1, #:abs_g1_nc:value
	movk x1, #:abs_g2_nc:value
	movk x1, #:abs_g3:value
	ldr w0, [x1]
	ret
