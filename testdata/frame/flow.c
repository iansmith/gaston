/* Temporaries that are needed across control flow: a value computed before a
   loop, a backward goto, a switch or a chain of && and || and read after it,
   where everything in between wants storage too. */
#include <stdio.h>

static int calls;
static int step(int x) { calls++; return x * 3 + 1; }
static long mix(long a, long b, long c, long d) { return a * 1000003 + b * 10007 + c * 101 + d; }

/* The left operand waits while a loop runs. */
static long after_loop(int n, long a, long b)
{
	long r = (a * 31 + b) + ({ long s = 0; for (int i = 0; i < n; i++) s += step(i) ^ (s >> 3); s; }) * (b - a);
	r += mix(a + 1, ({ long s = 1; int i = n; while (i-- > 0) s = s * 5 + i; s; }), b + 2,
	         ({ long s = 0; int i = 0; do { s -= i * a; } while (++i < n); s; }));
	return r;
}

/* The same with a backward goto, and with one that leaves the expression. */
static long across_goto(int n, long a, long b)
{
	long r = (a ^ (b << 7)) - ({ long s = 0; int k = 0; again: s += step(k) + a; if (++k < n) goto again; s; }) + (a * b);
	long t = 0;
	for (int i = 0; i < n; i++) {
		t += (i * a + 3) * ({ if (i == 4) goto out; (long)step(i); }) + (b >> i);
	}
out:
	return r * 7 + t;
}

/* The value of a switch is compared in one block after another. */
static long in_switch(int n, long a)
{
	long r = 0;
	for (int i = 0; i < n; i++) {
		switch ((int)((a + i * 7) % 11) + step(i) % 3) {
		case 0: r += a + i; break;
		case 1: r ^= step(i) + (r << 2); /* fall through */
		case 2: r -= i * (a | 5); break;
		case 5: case 6: r += (r >> 1) + ({ long s = 0; for (int k = 0; k < i; k++) s += k * a; s; }); break;
		case 9: continue;
		default: r = r * 3 + (i ? r / i : 1) + (a & i); break;
		case 12: r++;
		}
		r += (a + i) * (i & 1 ? step(i) : -step(i + 1)) + (i > 3 && step(i) > 20 || r % 5 == 1 ? a : -a);
	}
	return r;
}

/* Operands of ?:, && and ||, some with calls and loops of their own. */
static long choose(int n, long a, long b)
{
	long r = 0;
	for (int i = 0; i < n; i++) {
		r += (a + i) * ((i & 1) ? (b - i ? step(i) + (a > b ? a : b) : 7) : (i & 2) ? (a ^ b) + i : step(-i))
		   + ((i % 3 == 0 && step(i) % 2) || (a + i) % 4 == 1 || ({ int z = 0; for (int k = 0; k < 3; k++) z |= step(k) & 8; z; }))
		   - (b + i) * (step(i) > 40 ? r % 9 : r % 7);
	}
	return r;
}

/* A do-while whose condition has temporaries, around a body that has more. */
static long cond_loops(int n, long a)
{
	long r = 1; int i = 0;
	do {
		r = r * (a + i) + step(i) - (r >> 5);
		for (int k = (int)(r & 3); (k + a) * 2 < (a + 4) * 2 && k * step(k) < 400; k += 1 + (step(k) & 1))
			r += (k * a) ^ (r << 1);
	} while ((r & 0xffff) * 3 + i < (long)step(i) * 40000 && ++i < n);
	while ((r % 97 + step(i)) * 2 > (i-- * 5 + (a & 15)) * 2 && i > -n)
		r -= (r >> 3) * (a | 1) + i;
	return r;
}

int main(void)
{
	printf("%ld %ld %ld\n", after_loop(0, 3, 4), after_loop(7, -5, 11), after_loop(40, 123456, -789));
	printf("%ld %ld %ld\n", across_goto(1, 3, 4), across_goto(4, -5, 11), across_goto(30, 123456, -789));
	printf("%ld %ld %ld\n", in_switch(0, 3), in_switch(25, -5), in_switch(200, 123456));
	printf("%ld %ld %ld\n", choose(0, 3, 4), choose(9, -5, 11), choose(100, 123456, -789));
	printf("%ld %ld %ld\n", cond_loops(1, 3), cond_loops(9, -5), cond_loops(60, 12345));
	printf("%d\n", calls);
	return 0;
}
