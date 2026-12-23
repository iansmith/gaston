/* Signal handlers return through __restore and __restore_rt. */
#include "util.h"

#define SYS_rt_sigaction 134
#define SYS_getpid 172
#define SYS_kill 129
#define SA_SIGINFO 4
#define SA_RESTORER 0x04000000UL

void __restore(void);
void __restore_rt(void);
void load_saved_regs(const unsigned long *);
void store_saved_regs(unsigned long *);

struct ksigaction {
	void (*handler)(int);
	unsigned long flags;
	void (*restorer)(void);
	unsigned long mask;
};

static unsigned long before[18], clobber[18], after[18];
static struct { int sig, count, code; } seen;

static void on_signal(int sig)
{
	load_saved_regs(clobber);
	seen.sig = sig;
	seen.count++;
}

static void on_siginfo(int sig, int *info, void *uc)
{
	load_saved_regs(clobber);
	seen.sig = sig;
	seen.count++;
	seen.code = uc != 0 && info[0] == sig;
}

static long raise_and_compare(int sig)
{
	long i, r, n = 0;
	long pid = __syscall0(SYS_getpid);
	load_saved_regs(before);
	r = __syscall2(SYS_kill, pid, sig);
	store_saved_regs(after);
	for (i = 0; i < 18; i++) if (after[i] == before[i]) n++;
	return r ? r : n;
}

void _start_c(long *sp)
{
	struct ksigaction sa;
	int i;
	for (i = 0; i < 18; i++) {
		before[i] = 0x0f1e2d3c4b5a6978UL * (i + 1);
		clobber[i] = ~before[i];
	}
	check("one address", (long)__restore, (long)__restore_rt);
	sa.handler = on_signal;
	sa.flags = SA_RESTORER;
	sa.restorer = __restore;
	sa.mask = 0;
	check("sigaction", __syscall4(SYS_rt_sigaction, 10, (long)&sa, 0, 8), 0);
	check("registers after handler", raise_and_compare(10), 18);
	check("signal number", seen.sig, 10);

	sa.handler = (void (*)(int))on_siginfo;
	sa.flags = SA_RESTORER | SA_SIGINFO;
	sa.restorer = __restore_rt;
	check("sigaction siginfo", __syscall4(SYS_rt_sigaction, 12, (long)&sa, 0, 8), 0);
	check("registers after siginfo handler", raise_and_compare(12), 18);
	check("siginfo", seen.code, 1);
	for (i = 0; i < 1000; i++) raise_and_compare(12);
	check("every signal handled", seen.count, 1002);
	finish();
}
