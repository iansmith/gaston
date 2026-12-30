; What unit.c leaves undefined (TestMacOSAsmUnitObject).
	.data
	.globl _elsewhere
	.p2align 3
_elsewhere:
	.quad 1, 2
	.globl _maybe
_maybe:	.quad 0
	.subsections_via_symbols
