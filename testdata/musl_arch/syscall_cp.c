/* __syscall_cp_asm and its labels, used the way pthread_cancel.c does. */
#include "util.h"

#define SYS_read 63
#define SYS_pipe2 59
#define SYS_setitimer 103
#define SYS_rt_sigaction 134
#define SYS_getppid 173
#define SYS_mmap 222

long __syscall_cp_asm(volatile void *, long, long, long, long, long, long, long);
extern const char __cp_begin[1], __cp_end[1], __cp_cancel[1];
void __restore_rt(void);

struct word { int v, pad; };
struct ksigaction {
	void (*handler)(int, void *, void *);
	unsigned long flags;
	void (*restorer)(void);
	unsigned long mask;
};

static struct word cancel;
static int cancels;
static unsigned long pc_seen;

long __cancel(void)
{
	cancels++;
	return -125;
}

/* cancel_handler: a pc in [begin, end) means the syscall has had no effect. */
static void on_alarm(int sig, void *info, void *uc)
{
	unsigned long *pc = (unsigned long *)((char *)uc + 440);
	pc_seen = *pc;
	if (*pc >= (unsigned long)__cp_begin && *pc < (unsigned long)__cp_end)
		*pc = (unsigned long)__cp_cancel;
}

void _start_c(long *sp)
{
	struct ksigaction sa;
	struct { long isec, iusec, sec, usec; } timer;
	struct word fds, buf;
	unsigned long p;

	check("begin is the entry", (long)__cp_begin, (long)__syscall_cp_asm);
	check("end", (long)__cp_end - (long)__cp_begin, 40);
	check("cancel", (long)__cp_cancel - (long)__cp_begin, 44);

	cancel.pad = 1; /* the flag is the int, not its neighbour */
	check("syscall", __syscall_cp_asm(&cancel, SYS_getppid, 0, 0, 0, 0, 0, 0), __syscall0(SYS_getppid));
	p = __syscall_cp_asm(&cancel, SYS_mmap, 0, 4096, 3, 0x22, -1, 0);
	check("six arguments", p < -4096UL, 1);
	*(long *)p = 5;
	check("error", __syscall_cp_asm(&cancel, SYS_read, -1, 0, 0, 0, 0, 0), -9);
	check("not cancelled", cancels, 0);

	cancel.v = 1;
	check("cancelled before", __syscall_cp_asm(&cancel, SYS_getppid, 0, 0, 0, 0, 0, 0), -125);
	check("one cancel", cancels, 1);
	cancel.v = 0;

	/* Block in read; the signal moves the restarted syscall to __cp_cancel. */
	sa.handler = on_alarm;
	sa.flags = 0x04000000UL | 4 | 0x10000000; /* RESTORER SIGINFO RESTART */
	sa.restorer = __restore_rt;
	sa.mask = 0;
	__syscall4(SYS_rt_sigaction, 14, (long)&sa, 0, 8);
	__syscall2(SYS_pipe2, (long)&fds, 0);
	timer.isec = timer.iusec = timer.sec = 0;
	timer.usec = 20000;
	__syscall3(SYS_setitimer, 0, (long)&timer, 0);
	check("cancelled while blocked", __syscall_cp_asm(&cancel, SYS_read, fds.v, (long)&buf, 1, 0, 0, 0), -125);
	check("interrupted at the svc", pc_seen - (unsigned long)__cp_begin, 36);
	check("two cancels", cancels, 2);
	finish();
}
