// The symbols of the relocation checks: SYM is one of the names below.
	.data
	.zero 0x1238
	.globl ldef, hdef, pdef, wdef
	.hidden hdef
	.protected pdef
	.weak wdef
	.balign 16
local:	.quad 1, 2
ldef:	.quad 3, 4
hdef:	.quad 5, 6
pdef:	.quad 7, 8
wdef:	.quad 9, 10
	.type ldef, %object
	.size ldef, 16
	.globl absolute
	.set absolute, 0x120
	.section .tdata,"awT",%progbits
	.zero 0x12340
tlocal:	.quad 1, 2
	.globl tdef
tdef:	.quad 3, 4
	.weak wundef, twundef
	.type tdef, %object
	.text
	.zero 0x480
	.globl fdef
	.type fdef, %function
flocal:	ret
fdef:	ret
	.balign 16
	.globl _start_c
	.hidden _start_c
_start_c:
