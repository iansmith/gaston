/* Which cache lines the linker's __clear_cache works on. The test links this
   program (gcc compiles it) with two copies of the routine's instructions
   that take the value of CTR_EL0 as a third argument, so that both loops run
   on a processor that needs neither and with any line size; in the second
   copy the instruction-cache loop cleans the data cache instead. Cleaning a
   data cache line of an address that is not mapped is a fault at that
   address, so the program sees the first line of a range and whether the
   range goes on to a given byte: before and after a mapped page there is
   nothing. */
#define _GNU_SOURCE
#include <setjmp.h>
#include <signal.h>
#include <stdio.h>
#include <sys/mman.h>
#include <unistd.h>

void data_loop(void *begin, void *end, unsigned long ctr);
void insn_loop(void *begin, void *end, unsigned long ctr);

/* CTR_EL0: 4 << dline and 4 << iline bytes in a line; idc and dic say that
   the data and the instruction loop are not needed. */
#define CTR(dline, iline, idc, dic) ((unsigned long)(dic) << 29 | (unsigned long)(idc) << 28 | (dline) << 16 | (iline))

static sigjmp_buf back;
static char *volatile fault;

static void on_fault(int sig, siginfo_t *info, void *context)
{
	fault = info->si_addr;
	siglongjmp(back, 1);
}

static char *before, *page, *after; /* nothing, a page, nothing */

static void run(const char *what, void (*loop)(void *, void *, unsigned long), char *begin, char *end, unsigned long ctr)
{
	if (sigsetjmp(back, 1) == 0) {
		loop(begin, end, ctr);
		printf("%s: no fault\n", what);
	} else if (fault < page)
		printf("%s: fault at byte %ld of the page before\n", what, (long)(fault - before));
	else
		printf("%s: fault at byte %ld of the page after\n", what, (long)(fault - after));
}

int main(void)
{
	long size = sysconf(_SC_PAGESIZE);
	struct sigaction sa = {0};
	int i;

	before = mmap(0, 3 * size, PROT_READ | PROT_WRITE | PROT_EXEC, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
	if (before == MAP_FAILED)
		return 1;
	page = before + size;
	after = page + size;
	munmap(before, size);
	munmap(after, size);
	sa.sa_sigaction = on_fault;
	sa.sa_flags = SA_SIGINFO;
	sigaction(SIGSEGV, &sa, 0);
	sigaction(SIGBUS, &sa, 0);

	for (i = 0; i < 2; i++) {
		void (*loop)(void *, void *, unsigned long) = i ? insn_loop : data_loop;
		/* the loop under test with lines of 16 and of 256 bytes, the other
		   one with the other size, or left out */
		unsigned long small = i ? CTR(6, 2, 1, 0) : CTR(2, 6, 0, 1);
		unsigned long large = i ? CTR(2, 6, 1, 0) : CTR(6, 2, 0, 1);

		puts(i ? "instruction cache loop" : "data cache loop");
		run("first line, 16 bytes", loop, before + 250, before + 251, small);
		run("first line, 256 bytes", loop, before + 250 + 512, before + 251 + 512, large);
		run("first line, begin on a line", loop, before + 512, before + 513, large);
		run("whole page", loop, page, after, small);
		run("inside the page", loop, page + 5, after - 3, large);
		run("one byte more", loop, after - 100, after + 1, small);
		run("far more", loop, after - 1, after + 5000, large);
		run("last line of the page", loop, after - 1, after, large);
		run("empty, on a line", loop, before + 512, before + 512, large);
		run("empty, inside a line", loop, before + 250, before + 250, small); /* libgcc's does that line too */
		run("end before begin", loop, after + 512, page, small);
	}

	puts("neither loop");
	run("not needed", data_loop, before, after + 5000, CTR(4, 4, 1, 1));
	puts("both loops, as on a processor that needs them");
	run("page", data_loop, page, after, CTR(4, 4, 0, 0));
	run("into the page after", data_loop, page, after + 1, CTR(4, 4, 0, 0));
	return 0;
}
