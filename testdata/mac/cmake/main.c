/* The program of the project for CMake (CMakeLists.txt). */
#include <string.h>

void greet(const char *from, int a, int b);

int main(void) {
	char from[32] = "";
#ifdef HAVE_STRLCPY
	strlcpy(from, "a library", sizeof from);
#endif
	greet(from, 3, 4);
	return 0;
}
