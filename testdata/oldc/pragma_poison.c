/* "#pragma GCC poison": the identifiers are not to be written any more, but a
   macro defined before the pragma may still expand to them, which is what the
   pragma is for: the program keeps one way to reach a function and forbids
   the others. A header that calls itself a system header is one from there. */
#include <stdio.h>
#include <string.h>
#include "pragma_poison.h"

#define length(s) ((int)strlen(s))
#define COPY(d, s) strcpy(d, s)
#define LIMIT 8
#pragma GCC poison strlen strcpy sprintf
#pragma GCC poison strlen

#if 0
strlen is not read here
#elif LIMIT > 4
#define SHOWN 1
#endif

int main(void)
{
	char buf[LIMIT];

	COPY(buf, "poison");
	printf("%d %s %d\n", length(buf), buf, SHOWN);
	printf("%d\n", from_header(3));
	return 0;
}
