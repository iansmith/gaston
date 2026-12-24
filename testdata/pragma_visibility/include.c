/* As libraries built with -fvisibility=hidden do it: the system's
   declarations are named default, and the pop goes back to nothing. */
#pragma GCC visibility push(default)
#include <stdlib.h>
#include <string.h>
#pragma GCC visibility pop
#pragma GCC visibility push(hidden)
extern void *malloc(size_t);
char *dup(const char *s) { char *p = malloc(strlen(s) + 1); return p ? strcpy(p, s) : p; }
#pragma GCC visibility pop
void *calloc(size_t, size_t);
void *zero(size_t n) { return calloc(n, 1); }
