/* An asm label gives a declaration the symbol name of another one. */
#include <stdio.h>

typedef unsigned long size_type;

/* a symbol of the C library */
size_type length(const char *s) __asm__("strlen");
extern int show(const char *fmt, ...) __asm("printf");

/* symbols that this file defines */
int real_fn(int x) { return x * 2; }
int real_var = 41;
int alias_fn(int) asm("real_fn");
extern int alias_var asm("real_var");

/* definitions that a label renames; "clash" is also a name of its own */
int shown(int x) asm("hidden_name");
int shown(int x) { return x + 100; }
int counter asm("counter_symbol") = 3;
int tentative asm("tentative_symbol");
int by_symbol(int) asm("hidden_name");
extern int counter_too asm("counter_symbol");
extern int tentative_too asm("tentative_symbol");

/* two names that change places */
int first(void) asm("second");
int second(void) asm("first");
int first(void) { return 1; }
int second(void) { return 2; }

static int local_fn(int) asm("local_symbol");
static int local_fn(int x) { return x - 1; }

/* in initializers */
int (*table[])(int) = { alias_fn, by_symbol, local_fn };
int *addresses[] = { &alias_var, &counter_too };

/* a local variable with the name of a labelled function is not renamed */
static int shadow(void) { int shown = 9; return shown; }

int main(void)
{
	extern int inner(int) asm("real_fn");
	extern int show_line(const char *) asm("puts");
	show("%lu\n", length("four"));
	alias_var++;
	show("%d %d\n", alias_fn(4), real_var);
	show("%d %d\n", shown(1), by_symbol(2));
	counter++;
	tentative_too = 8;
	show("%d %d\n", counter_too, tentative);
	show("%d %d\n", first(), second());
	show("%d %d %d\n", table[0](5), table[1](5), table[2](5));
	show("%d %d\n", *addresses[0], *addresses[1]);
	show("%d %d\n", inner(6), shadow());
	show_line("done");
	return 0;
}
