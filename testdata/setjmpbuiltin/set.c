/* The half of the mixed program that calls __builtin_setjmp; jump.c comes
 * back to it, and check.c calls it with values in the registers that a
 * function preserves. */
extern void *mixed[5];
void jump_back(int);

int call_set(int n)
{
	volatile int v = n;
	if (__builtin_setjmp(mixed))
		return v + 1000;
	v += 1;
	jump_back(n);
	return -1;
}
