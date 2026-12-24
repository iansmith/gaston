/* Old programs write more after a directive than it takes: a second name
 * after #ifdef, as if it were #if; a comment without its delimiters after
 * #undef and #include. gcc warns and ignores the rest of the line. */
#include <stdio.h> for printf

#define UNIX 1
#define VERBOSE 1
#define EMPTY

#ifdef UNIX || VMS
#define SYSTEM "unix"
#else
#define SYSTEM "other"
#endif

#ifndef VMS && UNIX
#define VMS_TOO 0
#else
#define VMS_TOO 1
#endif

#undef VERBOSE no more messages
#ifdef VERBOSE
#define LEVEL 1
#else
#define LEVEL 0
#endif

/* nothing is extra here: comments, and a macro that expands to nothing where
 * gcc expands */
#include <stddef.h> EMPTY /* for size_t */
#undef UNIX // gone
#line 100 "renamed.c" EMPTY

#line 200 "again.c" 1

int main(void)
{
	size_t n = sizeof(int);
	printf("%s %d %d %d %d %s\n", SYSTEM, VMS_TOO, LEVEL, (int)(n > 0), __LINE__, __FILE__);
#ifdef UNIX
	printf("unix still defined\n");
#endif
	return 0;
}
