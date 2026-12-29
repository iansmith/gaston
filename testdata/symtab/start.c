/* The start of prog.c without a C library: the linker's _start calls _start_c,
 * and __syscall1 is the linker's too (muslprims.go). Nothing sets the thread
 * pointer, so this program is linked and looked at, and not run. */
int main(void);
long __syscall1(long, long);

void _start_c(long *sp)
{
	(void)sp;
	__syscall1(94, main()); /* exit_group */
	for (;;)
		;
}
