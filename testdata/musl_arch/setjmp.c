/* setjmp and longjmp: every name, return values, the stack pointer and the
 * callee-saved integer and FP registers, through calls that clobber them. */
#include "util.h"

typedef unsigned long jmp_buf_t[22 + 1 + 16]; /* __jb, __fl, __ss */

int setjmp(unsigned long *);
int _setjmp(unsigned long *);
int __setjmp(unsigned long *);
void longjmp(unsigned long *, int);
void _longjmp(unsigned long *, int);

/* x19-x28, then d8-d15; machine code from musl_arch_test.go */
void load_saved_regs(const unsigned long *);
void store_saved_regs(unsigned long *);

static unsigned long before[18], clobber[18], after[18];
static unsigned long jb[39];

static long same(void)
{
	long i, n = 0;
	store_saved_regs(after);
	for (i = 0; i < 18; i++) if (after[i] == before[i]) n++;
	return n;
}

static void deep(int depth, int val, int which)
{
	char pad[200];
	pad[depth] = depth;
	if (depth) {
		deep(depth - 1, val, which);
		pad[0]++;
		return;
	}
	load_saved_regs(clobber);
	if (which) _longjmp(jb, val);
	longjmp(jb, val);
}

static void round_trip(const char *name, int which, int val, int want)
{
	volatile int jumped = 0;
	long local[4];
	int r;
	local[0] = 11; local[3] = 44;
	load_saved_regs(before);
	if (which == 0) r = setjmp(jb);
	else if (which == 1) r = _setjmp(jb);
	else r = __setjmp(jb);
	if (!jumped) {
		put(name); put("\n");
		check("  direct return", r, 0);
		jumped = 1;
		deep(20, val, which);
		check("  longjmp returned", 1, 0);
	}
	check("  registers", same(), 18);
	check("  value", r, want);
	check("  locals", local[0] + local[3], 55);
}

void _start_c(long *sp)
{
	int i;
	for (i = 0; i < 18; i++) {
		before[i] = 0x0123456789abcdefUL * (i + 1);
		clobber[i] = ~before[i];
	}
	round_trip("setjmp", 0, 7, 7);
	round_trip("_setjmp", 1, 1, 1);
	round_trip("__setjmp", 2, 0x7fffffff, 0x7fffffff);
	round_trip("zero becomes one", 0, 0, 1);
	check("sp slot", jb[13] > (unsigned long)&i - 65536 && jb[13] < (unsigned long)sp, 1);
	check("unused slot", jb[12], 0);
	check("past the end", jb[22], 0);
	finish();
}
