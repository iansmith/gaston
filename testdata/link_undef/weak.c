/* Undefined weak symbols are 0, and a call of one does nothing. */
__attribute__((weak)) extern int maybe_object;
__attribute__((weak)) void maybe_function(void);
int *object = &maybe_object;
void (*function)(void) = maybe_function;

int main(void)
{
	maybe_function();
	if (&maybe_object || object) return 1;
	if (maybe_function || function) return 2;
	return 0;
}
