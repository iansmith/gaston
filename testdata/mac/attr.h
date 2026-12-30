// What attr_main.c and attr_other.c share (GAST-151).
//
// The program is the same on macOS and on Linux, but for how a section is
// named and how its two ends are found, which is here.

struct item {
	const char *name;
	int value;
};

#ifdef __APPLE__
// A section has the name of its segment before its own, and one of code says
// that it is: the linker of a Mac warns of a function in a section that does
// not. The linker defines the two ends of a section under these names, which
// no C name is like.
#define IN_ITEMS __attribute__((used, section("__DATA,__items")))
#define IN_FAST __attribute__((section("__TEXT,__fast,regular,pure_instructions")))
#define ITEMS_START __asm("section$start$__DATA$__items")
#define ITEMS_END __asm("section$end$__DATA$__items")
// May be missing where the program runs: said so, or come with a macOS later
// than the one that the program is for.
#define MAY_BE_MISSING __attribute__((weak_import))
#define SINCE_LATER __attribute__((availability(macos, introduced = 99.0)))
#else
#define IN_ITEMS __attribute__((used, section("items")))
#define IN_FAST __attribute__((section(".text.fast")))
#define ITEMS_START __asm("__start_items")
#define ITEMS_END __asm("__stop_items")
#define MAY_BE_MISSING __attribute__((weak))
#define SINCE_LATER __attribute__((weak))
#endif

extern struct item items_start[] ITEMS_START;
extern struct item items_end[] ITEMS_END;

int printf(const char *, ...);

// In attr_other.c.
int fast_twice(int);
int strength(void);
int lone(void);
extern int weak_number;
int unseen(int);
