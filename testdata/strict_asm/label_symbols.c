int func(int) __asm__("func_symbol");
int func(int x) { return x; }
int hidden(void) __asm("hidden_symbol") __attribute__((visibility("hidden")));
int hidden(void) { return 1; }
int weak_def(void) asm("weak_def_symbol") __attribute__((weak));
int weak_def(void) { return 2; }
extern int weak_undef(void) asm("weak_undef_symbol") __attribute__((weak));
extern int func_alias(int) asm("alias_symbol") __attribute__((weak, alias("func_symbol")));
extern int unused(void) asm("unused_symbol");
extern int called(int) asm("called_symbol");
int in_table(int) asm("in_table_symbol");

int data asm("data_symbol") = 4;
int common asm("common_symbol");
long array[3] asm("array_symbol") = { 1, 2, 3 };
extern int external asm("extern_symbol");
static int local asm("local_symbol") = 5;

/* names that change places: the attributes go with the declaration */
int swap_a(void) asm("swap_b") __attribute__((weak));
int swap_b(void) asm("swap_a");
int swap_a(void) { return 6; }
int swap_b(void) { return 7; }

int (*table[])(int) = { in_table, func };

int plain(void)
{
	extern int in_block(void) asm("in_block_symbol");
	return called(external) + data + common + (int)array[1] + local++ + in_block()
		+ func(1) + swap_a() + swap_b() + (weak_undef ? weak_undef() : 0);
}
