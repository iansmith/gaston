/* The start of a program that is linked without start-up files: the linker's
 * _start calls _start_c with the address of argc. The C library runs the
 * constructors and destructors. */
int main(int, char **);
int __libc_start_main(int (*)(int, char **), int, char **, void (*)(void), void (*)(void), void (*)(void), void *);
void _start_c(long *sp)
{
	__libc_start_main(main, (int)sp[0], (char **)(sp + 1), 0, 0, 0, sp);
}
