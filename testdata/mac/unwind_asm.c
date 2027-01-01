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

/* An asm goto restores on the fall-through and on the stub. The entry
 * still names X19 as saved at the stub's restore. */
int unwind_asm_goto(int x)
{
	__asm__ goto("cbz %w0, %l1" : : "r"(x) : "x19" : lab);
	return 1;
lab:
	return 2;
}
