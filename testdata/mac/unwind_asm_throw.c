/* C of gaston for GAST-182: the asm changes X19 to X28, then calls back
 * into C++ that throws. The caller's values have to come back. */
void unwind_asm_clobber(void (*cb)(void))
{
	__asm__ volatile(
		"mov x19, #0xdead\n"
		"mov x20, #0xdead\n"
		"mov x21, #0xdead\n"
		"mov x22, #0xdead\n"
		"mov x23, #0xdead\n"
		"mov x24, #0xdead\n"
		"mov x25, #0xdead\n"
		"mov x26, #0xdead\n"
		"mov x27, #0xdead\n"
		"mov x28, #0xdead\n"
		"blr %0"
		:
		: "r"(cb)
		: "x19", "x20", "x21", "x22", "x23", "x24", "x25", "x26", "x27", "x28",
		  "x30", "cc", "memory");
}
