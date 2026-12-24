/* Variable length arrays and alloca move the stack pointer; the frame stays
   where it is, and so does the shared storage in it. */
#include <stdio.h>
#include <alloca.h>
#include <string.h>

struct big { long v[5]; };

static struct big bg(long x) { struct big b = { { x, x + 1, x * 2, -x, x * x } }; return b; }
static long sumb(struct big b) { return b.v[0] + b.v[1] * 3 + b.v[2] * 5 + b.v[3] * 7 + b.v[4]; }
static long fill(long *p, int n, long seed) { long s = 0; for (int i = 0; i < n; i++) s += p[i] = seed * (i + 1) ^ i; return s; }

static long arrays(int n)
{
	long r = 0;
	for (int i = 1; i <= n; i++) {
		long a[i * 3 + 1];
		r += fill(a, i * 3 + 1, r + i) + sumb(bg(i)) * (a[i] & 7);
		{
			long b[(r & 15) + 2][i];
			r ^= fill(b[1], i, a[0]) + sumb(bg(b[1][i - 1] & 31)) + (long)sizeof b;
			if (i % 4 == 3)
				continue;
			r += b[1][0] * (a[i * 3] + 1);
		}
		r += a[i] + ({ long c[i + 2]; fill(c, i + 2, r) + sumb(bg(c[i + 1] & 3)); });
		if (r % 11 == 0)
			break;
	}
	return r;
}

static long allocas(int n)
{
	long r = 0;
	char *first = 0;
	for (int i = 0; i < n; i++) {
		char *p = alloca(i * 5 + 9);
		long *q = alloca(sizeof(long) * (i + 1));
		memset(p, 'a' + i, i * 5 + 8);
		p[i * 5 + 8] = 0;
		if (!first)
			first = p;
		r += fill(q, i + 1, i + 3) + sumb(bg(p[i])) * (long)strlen(p) + first[0] + (p != first);
		r += sumb(bg(q[i] & 7)) + (i & 1 ? sumb(bg(r & 3)) : q[0]) - (long)strlen(first);
	}
	return r;
}

/* A jump out of the scope of an array, back to before it. */
static long jumps(int n)
{
	long r = 0;
	int round = 0;
again:
	{
		long a[n + round + 1];
		r += fill(a, n + round + 1, r + round) + sumb(bg(round)) * (a[round] | 1);
		if (++round < 5)
			goto again;
		r += (long)sizeof a + a[0];
	}
	return r;
}

int main(void)
{
	printf("%ld %ld %ld\n", arrays(1), arrays(6), arrays(40));
	printf("%ld %ld %ld\n", allocas(1), allocas(6), allocas(40));
	printf("%ld %ld\n", jumps(1), jumps(30));
	return 0;
}
