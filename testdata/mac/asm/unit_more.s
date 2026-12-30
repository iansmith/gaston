; What unit.c leaves undefined (TestMacOSAsmUnitObject).
	.data
	.globl _elsewhere
	.p2align 3
_elsewhere:
	.quad 1, 2
	.globl _maybe
_maybe:	.quad 0
	.text
	.globl _other.v2
	.p2align 2
_other.v2:
	ret
	.subsections_via_symbols
