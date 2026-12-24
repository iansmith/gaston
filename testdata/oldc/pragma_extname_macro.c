/* A header that renames a function for the linker asks the compiler first
   whether it has "#pragma redefine_extname": __PRAGMA_REDEFINE_EXTNAME says
   so, in the system headers of Solaris and in gcc. Without the macro such a
   header falls back to a macro of its own, or gives up. */
#include <stdio.h>

#ifdef __PRAGMA_REDEFINE_EXTNAME
#pragma redefine_extname lookup lookup_v2
#else
#error this compiler has no #pragma redefine_extname
#endif

int lookup(int key);

int lookup_v2(int key)
{
	return key * 2;
}

int main(void)
{
	printf("%d %d\n", __PRAGMA_REDEFINE_EXTNAME, lookup(21));
	return 0;
}
