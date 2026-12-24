// Every access to a volatile object happens, also where its value is not
// used: "v;" reads v. While a statement runs, the page of the object under
// test cannot be accessed: an access traps, and the handler reports it and
// goes on behind the instruction. What a load delivers is then arbitrary, so
// no statement here depends on it. Between closing the page and opening it
// again nothing may touch another object that could be in it, the C library's
// included: hence the bare system calls, and the pipe that does the counting.
#define _GNU_SOURCE
#include <fcntl.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <sys/mman.h>
#include <sys/syscall.h>
#include <ucontext.h>
#include <unistd.h>

#define REPORT 100 /* the descriptor the handler writes to */

static void on_access(int sig, siginfo_t *info, void *context) {
	ucontext_t *uc = context;
	char one = 1;
	syscall(SYS_write, (long)REPORT, &one, 1L);
	uc->uc_mcontext.pc += 4;
}

// reported returns the number of accesses since the last call.
static int reported(int fd) {
	char buf[64];
	long n = read(fd, buf, sizeof buf);
	return n < 0 ? 0 : (int)n;
}

#define COUNT(object, statement) \
	do { \
		void *page = (void *)((uintptr_t)&(object) & -pagesize); \
		syscall(SYS_mprotect, page, pagesize, (long)PROT_NONE); \
		statement; \
		syscall(SYS_mprotect, page, pagesize, (long)(PROT_READ | PROT_WRITE)); \
		printf("%-24s %d\n", #statement, reported(fds[0])); \
	} while (0)

static volatile int v;
static volatile unsigned char c;
static volatile short h;
static volatile long l;
static volatile float f;
static volatile double d;
static volatile _Bool b;
static int *volatile p;
static volatile int a[4];
static struct { volatile int m; } s;
static int plain;

int main(void) {
	struct sigaction sa = {0};
	long pagesize = sysconf(_SC_PAGESIZE);
	int fds[2], x;
	double y;
	volatile int *q = a;
	if (pipe(fds) != 0 || dup2(fds[1], REPORT) < 0 || fcntl(fds[0], F_SETFL, O_NONBLOCK) != 0)
		return 2;
	sa.sa_sigaction = on_access;
	sa.sa_flags = SA_SIGINFO;
	sigaction(SIGSEGV, &sa, 0);

	COUNT(v, v);
	COUNT(v, (void)v);
	COUNT(v, (v));
	COUNT(v, (v, v));
	COUNT(v, (v, v, v));
	COUNT(v, x = v);
	COUNT(v, x = v + v);
	COUNT(v, x = (v, 1));
	COUNT(v, x = v * 0);
	COUNT(v, x = 0 && v);
	COUNT(v, x = 1 || v);
	COUNT(v, x = sizeof v);
	COUNT(v, v = 1);
	COUNT(v, v = v);
	COUNT(v, v++);
	COUNT(v, ++v);
	COUNT(v, v += 2);
	COUNT(v, x = v = 1);
	COUNT(v, *&v);
	COUNT(v, v ? 1 : 2);
	COUNT(c, c);
	COUNT(c, x = c + c);
	COUNT(h, h);
	COUNT(l, l);
	COUNT(l, (l, l));
	COUNT(f, f);
	COUNT(f, y = f + f);
	COUNT(d, d);
	COUNT(d, (void)d);
	COUNT(d, y = d * d);
	COUNT(b, b);
	COUNT(p, p);
	COUNT(p, x = p == 0);
	COUNT(a, a[1]);
	COUNT(a, a);
	COUNT(a, *a);
	COUNT(a, x = a[0] + a[3]);
	COUNT(a, *q);
	COUNT(a, q[2]);
	COUNT(a, x = *q + *q);
	COUNT(s, s.m);
	COUNT(s, (void)s.m);
	COUNT(s, s.m = s.m);
	COUNT(plain, plain);
	(void)x, (void)y;
	return 0;
}
