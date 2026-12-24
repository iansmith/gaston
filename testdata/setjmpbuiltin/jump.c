/* The half of the mixed program that calls __builtin_longjmp. With CLOBBER,
 * for gcc, it first changes every register that a function preserves: the
 * function that called __builtin_setjmp has to bring them back. */
void *mixed[5];

__attribute__((noinline)) static void leave(void)
{
	__builtin_longjmp(mixed, 1);
}

void jump_back(int n)
{
#ifdef CLOBBER
	__asm__ volatile("mov x19, #19\n\tmov x20, #20\n\tmov x21, #21\n\tmov x22, #22\n\tmov x23, #23\n\t"
			 "mov x24, #24\n\tmov x25, #25\n\tmov x26, #26\n\tmov x27, #27\n\tmov x28, #28\n\t"
			 "fmov d8, x19\n\tfmov d9, x19\n\tfmov d10, x19\n\tfmov d11, x19\n\t"
			 "fmov d12, x19\n\tfmov d13, x19\n\tfmov d14, x19\n\tfmov d15, x19"
			 : : : "x19", "x20", "x21", "x22", "x23", "x24", "x25", "x26", "x27", "x28",
			 "d8", "d9", "d10", "d11", "d12", "d13", "d14", "d15");
#endif
	if (n)
		leave();
}
