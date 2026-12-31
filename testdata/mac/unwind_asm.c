/* An asm statement that changes registers a function keeps for its caller
 * (GAST-182). The statement saves them, and the tables of the unwinder say
 * where they are while it runs. */
void unwind_asm_saved(void)
{
	__asm__ volatile("nop" ::: "x19", "d8");
}

/* Two statements in a row: the second has its own save, and the first
 * is no longer described after its restore. */
void unwind_asm_two(void)
{
	__asm__ volatile("nop" ::: "x19");
	__asm__ volatile("nop" ::: "x20");
}
