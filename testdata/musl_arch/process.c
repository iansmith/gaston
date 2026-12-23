/* vfork, __clone as a process and as a thread, and __unmapself. */
#include "util.h"

#define SYS_exit 93
#define SYS_futex 98
#define SYS_getpid 172
#define SYS_gettid 178
#define SYS_munmap 215
#define SYS_mmap 222
#define SYS_mincore 232
#define SYS_wait4 260
#define STACK 65536
/* VM FS FILES SIGHAND THREAD SYSVSEM SETTLS PARENT_SETTID CHILD_CLEARTID */
#define THREAD_FLAGS 0x3d0f00

long vfork(void);
long __clone(int (*)(void *), void *, int, void *, int *, void *, int *);
void __unmapself(void *, unsigned long);
unsigned long __get_tp(void);

long __syscall_ret(unsigned long r) { return r > -4096UL ? -1 : (long)r; }

struct word { int v, pad; };
static struct word shared, ptid, ctid;
static struct { unsigned long sp, tp, arg; long pid, tid; } child;
static long tls[4];

static long wait_status(long pid)
{
	struct word st;
	st.v = -1;
	if (__syscall4(SYS_wait4, pid, (long)&st, 0, 0) != pid) return -1;
	return st.v;
}

static long run_vfork(void)
{
	long marker = 1234;
	long pid = vfork();
	if (pid == 0) {
		/* the parent is suspended, and sees this */
		shared.v = shared.v + 1;
		__syscall1(SYS_exit, 21);
	}
	check("vfork shares memory", shared.v, 1);
	check("vfork keeps the frame", marker, 1234);
	return pid;
}

static int in_process(void *arg)
{
	struct word *w = arg;
	w->v = 99; /* a copy: no CLONE_VM */
	return w->pad;
}

static void record(void *arg)
{
	int here;
	child.sp = (unsigned long)&here;
	child.tp = __get_tp();
	child.arg = (unsigned long)arg;
	child.pid = __syscall0(SYS_getpid);
	child.tid = __syscall0(SYS_gettid);
}

static int in_thread(void *arg)
{
	record(arg);
	return 5;
}

static int unmapping_thread(void *arg)
{
	record(arg);
	__unmapself(arg, STACK);
	child.arg = 0; /* not reached */
	return 0;
}

static void join(void)
{
	int v;
	while ((v = ctid.v)) __syscall4(SYS_futex, (long)&ctid, 0, v, 0);
}

static char *run_thread(const char *name, int (*fn)(void *))
{
	char *stack = (char *)__syscall6(SYS_mmap, 0, STACK, 3, 0x22, -1, 0);
	char *top = stack + STACK - 5; /* __clone aligns it */
	long tid;
	put(name); put("\n");
	ctid.v = 1;
	tid = __clone(fn, top, THREAD_FLAGS, stack, &ptid.v, tls, &ctid.v);
	check("  created", tid > 0, 1);
	join();
	check("  parent tid", ptid.v, tid);
	check("  own tid", child.tid, tid);
	check("  same process", child.pid, __syscall0(SYS_getpid));
	check("  argument", child.arg == (unsigned long)stack, 1);
	check("  its stack", child.sp > (unsigned long)stack && child.sp < (unsigned long)top, 1);
	check("  its thread pointer", child.tp == (unsigned long)tls, 1);
	return stack;
}

static long mapped(char *p)
{
	char vec[STACK / 4096];
	return __syscall3(SYS_mincore, (long)p, STACK, (long)vec);
}

void _start_c(long *sp)
{
	struct word w;
	char *stack;
	long pid;

	pid = run_vfork();
	check("vfork status", wait_status(pid), 21 << 8);

	stack = (char *)__syscall6(SYS_mmap, 0, STACK, 3, 0x22, -1, 0);
	w.v = 3; w.pad = 9;
	pid = __clone(in_process, stack + STACK, 17, &w, 0, 0, 0);
	check("clone status is the return value", wait_status(pid), 9 << 8);
	check("clone without VM copies", w.v, 3);
	check("clone error", __clone(in_process, stack + STACK, 0x10000, &w, 0, 0, 0), -22);

	stack = run_thread("thread", in_thread);
	check("  stack still mapped", mapped(stack), 0);
	__syscall2(SYS_munmap, (long)stack, STACK);
	stack = run_thread("thread that unmaps its stack", unmapping_thread);
	check("  stack unmapped", mapped(stack), -12);
	finish();
}
