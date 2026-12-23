int renamed(int) __asm__("actual");
extern int var __asm("other");
extern __typeof__(renamed) redir __asm__("redir_target");
int f(void)
{
	return renamed(var);
}
