/* The functions of .preinit_array run before the constructors. (musl does
 * not run them in a program that is linked statically.) */
#include <stdio.h>

static void before(void) { printf("preinit\n"); }
static void (*entry)(void) __attribute__((section(".preinit_array"), used)) = before;

__attribute__((constructor(101))) static void set_up(void) { printf("constructor\n"); }

int main(void)
{
	printf("main\n");
	return 0;
}
