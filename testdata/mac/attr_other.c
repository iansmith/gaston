// The other file of attr_main.c.
#include "attr.h"

__attribute__((constructor)) static void other_start(void) { printf("start: other file\n"); }
__attribute__((destructor)) static void other_end(void) { printf("end: other file\n"); }

static struct item three IN_ITEMS = {"three", 300};
struct item four IN_ITEMS = {"four", 4000};

IN_FAST int fast_twice(int a) { return 2 * a; }

// Weak: one that attr_main.c defines too, one that is alone, and a variable.
__attribute__((weak)) int strength(void) { return 1; }
__attribute__((weak)) int lone(void) { return 7; }
__attribute__((weak)) int weak_number = 11;

// For the files of the program only.
__attribute__((visibility("hidden"))) int unseen(int a) { return a * 7; }
