// An absolute address in the immediates of MOVZ and MOVK: what TinyCC emits for
// the address of every object and function, and gas for ":abs_g0:" and the like.
.globl whole, three, as_tcc, small, medium, load, function, absolute16, absolute32
absolute16 = 0xfedc
absolute32 = 0x89abcdef
.text
whole:	movz x0, #:abs_g3:table
	movk x0, #:abs_g2_nc:table
	movk x0, #:abs_g1_nc:table
	movk x0, #:abs_g0_nc:table
	ret
three:	movz x0, #:abs_g2:table+24	// checked: the address has no more than 48 bits
	movk x0, #:abs_g1_nc:table+24
	movk x0, #:abs_g0_nc:table+24
	ret
as_tcc:	movz x0, #:abs_g0_nc:table+40	// TinyCC's order, from the lowest bits up
	movk x0, #:abs_g1_nc:table+40
	movk x0, #:abs_g2_nc:table+40
	movk x0, #:abs_g3:table+40
	ret
small:	movz x0, #:abs_g0:absolute16
	ret
medium:	movz w0, #:abs_g1:absolute32	// a 32-bit register
	movk w0, #:abs_g0_nc:absolute32
	ret
load:	movz x1, #:abs_g1:table+48
	movk x1, #:abs_g0_nc:table+48
	ldr x0, [x1]
	ret
function:
	movz x0, #:abs_g1:called
	movk x0, #:abs_g0_nc:called
	ret
