/* Functions that return twice. After setjmp returns again, and in the parent
   after vfork, what was computed before the call is read although everything
   after the call has run in between; nothing in such a function shares its
   storage. */
#include <stdio.h>
#include <setjmp.h>
#include <unistd.h>
#include <sys/wait.h>

struct big { long v[5]; };

static jmp_buf jb;
static sigjmp_buf sjb;
static int churned;

static struct big bg(long x) { struct big b = { { x, x + 1, x * 2, -x, x * x } }; return b; }
static long sumb(struct big b) { return b.v[0] + b.v[1] * 3 + b.v[2] * 5 + b.v[3] * 7 + b.v[4]; }

/* Uses a lot of stack below the caller, then comes back the short way. */
static void churn(int depth, int how)
{
	volatile long fill[16];
	for (int i = 0; i < 16; i++)
		fill[i] = depth * 1000 + i;
	churned += (int)fill[depth & 15] & 1;
	if (depth > 0)
		churn(depth - 1, how);
	else if (how == 1)
		longjmp(jb, 7);
	else if (how == 2)
		siglongjmp(sjb, 9);
}

static long with_setjmp(long a, long b)
{
	volatile int round = 0;
	long kept = a * 1000 + b;            /* not changed after setjmp: keeps its value */
	struct big s = bg(a);
	/* The left operand and the struct value wait across both returns. */
	long r = (a * 31 + b) + sumb(bg(b)) * 2 + setjmp(jb) * 100000;
	/* Much is computed between the first return and the second. */
	long t = sumb(bg(r & 7)) + sumb(bg(r & 3)) * (a + 1) + (r ^ (r >> 3)) * 5 + (b - a) * (a + b);
	t += sumb((struct big){ { t, 1, 2, 3, 4 } }) + ({ long z = 0; for (int i = 0; i < 9; i++) z += i * t; z; });
	if (round++ == 0)
		churn(6, 1);
	return r + kept * 3 + sumb(s) + (t & 0xff) + round * 1000000000L;
}

static long with_sigsetjmp(long a, long b)
{
	volatile long seen = 0;
	long r = (a ^ (b << 9)) - sumb(bg(a + b));
	switch (sigsetjmp(sjb, 1)) {
	case 0:
		seen += sumb(bg(r & 15)) + (a * b - r) * 3;
		churn(4, 2);
		return -1;
	case 9:
		return r * 7 + seen + sumb(bg(a)) + (a * 31 + b);
	}
	return -2;
}

static long with_vfork(long a, long b)
{
	long kept = a * 77 + b;
	int status = 0;
	pid_t child;
	long r = (a * 31 + b) * 3 + ((child = vfork()) == 0 ? 1 : 2);
	if (child == 0) {
		/* The child runs on the parent's stack until it exits. */
		long t = (a + 5) * (b + 7) - (a ^ b) * 3 + (a << 2) + (b >> 1) + a * b * 11;
		_exit((int)(t & 0x3f) + 1);
	}
	waitpid(child, &status, 0);
	return r + kept + WEXITSTATUS(status) * 1000 + (a - b) * (a + b);
}

int main(void)
{
	printf("%ld %ld\n", with_setjmp(3, 4), with_setjmp(-12345, 678));
	printf("%ld %ld\n", with_sigsetjmp(3, 4), with_sigsetjmp(-12345, 678));
	printf("%ld %ld\n", with_vfork(3, 4), with_vfork(-12345, 678));
	printf("%d\n", churned);
	return 0;
}
