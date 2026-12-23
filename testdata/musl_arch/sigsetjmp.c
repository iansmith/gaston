/* sigsetjmp: without a mask it is setjmp; with one, both returns pass through
 * __sigsetjmp_tail, which saves the mask or restores it. */
#include "util.h"

#define SYS_rt_sigprocmask 135

int sigsetjmp(unsigned long *, int);
int __sigsetjmp(unsigned long *, int);
void longjmp(unsigned long *, int);
void load_saved_regs(const unsigned long *);
void store_saved_regs(unsigned long *);

static unsigned long before[18], clobber[18], after[18];
static unsigned long jb[39];
static int tails;

/* As in musl's sigsetjmp_tail.c. */
int __sigsetjmp_tail(unsigned long *b, int ret)
{
	void *p = b + 23;
	tails++;
	__syscall4(SYS_rt_sigprocmask, 2, (long)(ret ? p : 0), (long)(ret ? 0 : p), 8);
	return ret;
}

static unsigned long mask(void)
{
	unsigned long m = 0;
	__syscall4(SYS_rt_sigprocmask, 0, 0, (long)&m, 8);
	return m;
}

static void block(unsigned long m)
{
	__syscall4(SYS_rt_sigprocmask, 2, (long)&m, 0, 8);
}

static long same(void)
{
	long i, n = 0;
	store_saved_regs(after);
	for (i = 0; i < 18; i++) if (after[i] == before[i]) n++;
	return n;
}

static void jump(int val)
{
	load_saved_regs(clobber);
	block(0x800);
	longjmp(jb, val);
}

static int try(int which, int save, int val)
{
	volatile int jumped = 0;
	int r;
	load_saved_regs(before);
	if (which) r = __sigsetjmp(jb, save);
	else r = sigsetjmp(jb, save);
	if (!jumped) {
		check("direct return", r, 0);
		check("direct registers", same(), 18);
		jumped = 1;
		jump(val);
	}
	check("registers", same(), 18);
	return r;
}

void _start_c(long *sp)
{
	int i;
	for (i = 0; i < 18; i++) {
		before[i] = 0x1032547698badcfeUL * (i + 1);
		clobber[i] = ~before[i];
	}
	block(0x200);
	check("value, no mask", try(0, 0, 3), 3);
	check("mask kept", mask(), 0x800);
	check("no tail call", tails, 0);

	block(0x200);
	check("value, mask", try(1, 1, 4), 4);
	check("mask restored", mask(), 0x200);
	check("two tail calls", tails, 2);
	finish();
}
