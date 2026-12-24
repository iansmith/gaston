/* A program that is linked without a C library: _start runs the constructors,
 * and the destructors when main returns. */
long write(int, const void *, unsigned long);

static int state;

__attribute__((constructor)) static void set_up(void) { state = 40; write(1, "constructor\n", 12); }
__attribute__((destructor)) static void tear_down(void) { write(1, "destructor\n", 11); }
__attribute__((destructor)) static void tear_down_first(void) { write(1, "destructor, last defined\n", 25); }

int main(void)
{
	write(1, "main\n", 5);
	return state + 2;
}
