/* The pragmas that speak of a symbol: #pragma weak, with and without an
   alias, before and after the declaration, and #pragma redefine_extname. */
#include <stdio.h>

#pragma weak missing              /* nothing defines it: its address is null */
extern int missing(void);

extern int gone;
#pragma weak gone                 /* after the declaration */

#pragma redefine_extname say puts /* the next declaration of say is puts */
extern int say(const char *);

extern int length(const char *);
#pragma redefine_extname length strlen_ /* and one that came before */
int strlen_(const char *s) { int n = 0; while (s[n]) n++; return n; }

int real(int x) { return x + 1; }
int counter = 40;
#pragma weak also = real          /* an alias that is declared */
extern int also(int);
#pragma weak count = counter      /* and one of an object */
extern int count;

int later(void) { return 5; }
#pragma weak later                /* weak, and defined all the same */

#define NAME real
#pragma weak NAME                 /* no macro is expanded: real stays strong */

int main(void) {
	int (*p)(int) = also;
	say("renamed");
	printf("%d %d\n", missing ? missing() : -1, &gone ? 1 : 0);
	printf("%d %d %d\n", also(1), p == real, length("four"));
	count += 2;
	printf("%d %d %d\n", counter, &count == &counter, later());
	return count;
}
