/* The program of the project that CMake and Meson build (CMakeLists.txt,
   meson.build). */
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
