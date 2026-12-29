/* One symbol of each kind, for the symbol table of an executable or a shared
 * library (execsymtab.go). No header: the program runs with any C library.
 * It exits with 0. */
static int symtab_counter;                       /* local, zero */
static const int symtab_table[4] = {1, 2, 3, 5}; /* local, read-only */
int symtab_shared = 7;                           /* global, with a value */
int symtab_zero[3];                              /* global, zero */
__thread int symtab_thread = 3;                  /* thread-local, with a value */
__thread int symtab_thread_zero;                 /* thread-local, zero */

__attribute__((weak)) int symtab_weak(void) { return 1; }
__attribute__((visibility("hidden"))) int symtab_hidden(void) { return 2; }
static int symtab_local(int i) { return symtab_counter += symtab_table[i & 3]; }

int main(void)
{
	return symtab_local(1) + symtab_weak() + symtab_hidden() + symtab_shared + symtab_zero[1] +
	       symtab_thread + symtab_thread_zero - 15;
}
