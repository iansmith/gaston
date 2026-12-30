/* What a Mac shows of the stack of a program (GAST-160). Four calls deep the
 * program asks backtrace() who called it, or writes through a null pointer:
 * "crash" leaves that to the system, which writes a report, and "handler"
 * takes the signal and asks backtrace() there. */
#include <dlfcn.h>
#include <execinfo.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

static const char *mode = "";

/* names prints the functions that the addresses are in, as far as main. A
 * line of backtrace_symbols is "2   prog   0x0000000100003e94 third + 36". */
static void names(void **pcs, int n)
{
	char **lines = backtrace_symbols(pcs, n);
	for (int i = 0; i < n; i++) {
		char name[128] = "?";
		sscanf(lines[i], "%*d %*s %*s %127s", name);
		printf("%s\n", name);
		if (!strcmp(name, "main"))
			break;
	}
	free(lines);
}

static void on_fault(int sig, siginfo_t *info, void *context)
{
	void *pcs[32];
	Dl_info where;
	ucontext_t *uc = context;
	void *pc = (void *)uc->uc_mcontext->__ss.__pc;

	printf("signal %d in %s\n", sig, dladdr(pc, &where) && where.dli_sname ? where.dli_sname : "?");
	names(pcs, backtrace(pcs, 32));
	fflush(stdout);
	_exit(0);
}

int fourth(int n)
{
	int local[4] = { n, n + 1, n + 2, n + 3 };

	if (!strcmp(mode, "crash") || !strcmp(mode, "handler")) {
		*(volatile int *)0 = n;
	} else {
		void *pcs[32];
		names(pcs, backtrace(pcs, 32));
	}
	return local[n & 3];
}

int third(int n) { return fourth(n + 1) + 1; }
int second(int n) { return third(n + 1) + 1; }
int first(int n) { return second(n + 1) + 1; }

int main(int argc, char **argv)
{
	if (argc > 1)
		mode = argv[1];
	if (!strcmp(mode, "handler")) {
		struct sigaction act;
		memset(&act, 0, sizeof act);
		act.sa_sigaction = on_fault;
		act.sa_flags = SA_SIGINFO;
		sigaction(SIGSEGV, &act, 0);
		sigaction(SIGBUS, &act, 0);
	}
	printf("%d\n", first(1));
	fflush(stdout);
	return 0;
}
