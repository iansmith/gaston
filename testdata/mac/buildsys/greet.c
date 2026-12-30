/* The library of the project that CMake and Meson build (CMakeLists.txt,
   meson.build). */
#include <stdio.h>

int greet_sum(int a, int b) { return a + b; }

void greet(const char *from, int a, int b) { printf("greetings from %s, %d + %d = %d\n", from, a, b, greet_sum(a, b)); }
