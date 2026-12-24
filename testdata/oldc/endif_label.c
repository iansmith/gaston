/* Old programs name the condition after #else and #endif. The tokens mean
 * nothing: gcc warns and ignores them. */
#include <stdio.h>

#define DEBUG 1
#define LEVEL 2

#ifdef DEBUG
#define MODE "debug"
#else DEBUG
#define MODE "release"
#endif DEBUG

#ifndef UNSET
#if LEVEL > 1
#define DEPTH 2
#else LEVEL > 1
#define DEPTH 1
#endif LEVEL > 1
#else !UNSET
#define DEPTH 0
#endif !UNSET

#if 0
/* not looked at in a group that is skipped */
#ifdef DEBUG
#else DEBUG
#endif DEBUG "unterminated
#endif not zero

int main(void)
{
	printf("%s %d\n", MODE, DEPTH);
	return 0;
}
