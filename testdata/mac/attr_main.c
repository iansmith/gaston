// What else an object file says (GAST-151): constructors and destructors
// with and without a priority, sections that the program names, weak
// definitions and weak references, a symbol that only the program sees, and
// one that the linker is to keep. With attr_other.c it prints attr.want, on
// macOS and on Linux alike.
#include "attr.h"

// ── at the start and at the end ─────────────────────────────────────────────
//
// Only this file gives priorities. A linker of Linux orders the constructors
// of all files by priority; on macOS a file's are in order and the files
// follow each other, which is the same as long as one file has them.

static int started;

__attribute__((constructor)) static void plain_start(void) { printf("%d start: plain\n", ++started); }
__attribute__((constructor(101))) static void early_start(void) { printf("%d start: early\n", ++started); }
__attribute__((constructor(200))) void second_start(void) { printf("%d start: second\n", ++started); }
__attribute__((constructor)) static void plain_start_again(void) { printf("%d start: plain again\n", ++started); }

__attribute__((destructor)) static void plain_end(void) { printf("end: plain\n"); }
__attribute__((destructor(101))) static void late_end(void) { printf("end: last of all\n"); }
__attribute__((destructor(101))) static void late_end_before(void) { printf("end: last but one\n"); }
__attribute__((destructor)) void plain_end_again(void) { printf("end: plain again\n"); }

// At the start and at the end.
__attribute__((constructor(300), destructor(300))) static void both(void) { printf("both, after %d\n", started); }

// ── sections of the program's own ───────────────────────────────────────────

static struct item one IN_ITEMS = {"one", 1};
static struct item two IN_ITEMS = {"two", 20};

IN_FAST int fast_add(int a, int b) { return a + b; }

// ── weak ────────────────────────────────────────────────────────────────────

// attr_other.c has a weak one, which this takes the place of.
int strength(void) { return 2; }

// Each is there: the address is looked at, and not known to the compiler.
extern int getpid(void) MAY_BE_MISSING;
extern int getppid(void) SINCE_LATER;

// ── kept ────────────────────────────────────────────────────────────────────

__attribute__((used)) static int kept_number = 5;
__attribute__((used)) static int kept_function(void) { return kept_number; }

int main(void) {
	// In which order a compiler puts the items of a file is its own matter.
	int sum = 0, named = 0;
	for (struct item *p = items_start; p < items_end; p++) {
		sum += p->value;
		named += p->name[0] == 'o' || p->name[0] == 't' || p->name[0] == 'f';
	}
	printf("items: %d, with a name %d, their sum %d\n", (int)(items_end - items_start), named, sum);
	printf("fast: %d %d\n", fast_add(3, 4), fast_twice(21));
	printf("weak: strength %d, lone %d, number %d\n", strength(), lone(), weak_number);
	printf("there: %d %d\n", getpid != 0 && getpid() > 0, getppid != 0 && getppid() > 0);
	printf("unseen: %d\n", unseen(6));
	printf("main ends\n");
	return 0;
}
