/* Two processes hammer shared memory, so a primitive that is not atomic loses
 * updates. The child is a plain fork: clone(SIGCHLD) with no new stack. */
#include "util.h"
#include "atomic_arch.h"

#define SYS_wait4 260
#define SYS_clone 220
#define SYS_mmap 222
#define N 300000

struct shared {
	volatile int add, cas, bits, lock, guarded;
	volatile uint64_t bits64;
	void *volatile ptr;
};

static void work(struct shared *s, int side)
{
	int i, old;
	void *q;
	int bit = 1 << side;
	uint64_t bit64 = (uint64_t)1 << (40 + side);
	for (i = 0; i < N; i++) {
		a_fetch_add(&s->add, 1);

		do old = s->cas;
		while (a_cas(&s->cas, old, old + 1) != old);

		do q = s->ptr;
		while (a_cas_p(&s->ptr, q, (void *)((long)q + 1)) != q);

		/* each side owns one bit of a shared word */
		if (a_fetch_or(&s->bits, bit) & bit) s->guarded = -1000000000;
		if (!(a_fetch_and(&s->bits, ~bit) & bit)) s->guarded = -1000000000;
		a_or_64(&s->bits64, bit64);
		if (!(s->bits64 & bit64)) s->guarded = -1000000000;
		a_and_64(&s->bits64, ~bit64);
		if (s->bits64 & bit64) s->guarded = -1000000000;

		/* spin lock from a_swap, released with a barrier */
		while (a_swap(&s->lock, 1)) ;
		s->guarded = s->guarded + 1;
		a_barrier();
		s->lock = 0;
		a_barrier();
	}
}

void _start_c(long *p)
{
	struct { int status, pad; } st; /* the kernel writes 4 bytes */
	struct shared *s = (struct shared *)__syscall6(SYS_mmap, 0, 4096, 3, 0x21, -1, 0);
	long pid = __syscall5(SYS_clone, 17, 0, 0, 0, 0);
	if (pid == 0) {
		work(s, 1);
		__syscall1(SYS_exit_group, 0);
	}
	work(s, 0);
	st.status = -1;
	check("wait", __syscall4(SYS_wait4, pid, (long)&st.status, 0, 0), pid);
	check("child status", st.status, 0);
	check("fetch_add", s->add, 2 * N);
	check("cas", s->cas, 2 * N);
	check("cas_p", (long)s->ptr, 2 * N);
	check("bits", s->bits, 0);
	check("bits64", s->bits64, 0);
	check("lock", s->guarded, 2 * N);
	finish();
}
