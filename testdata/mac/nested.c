/* Nested functions for macOS: the static chain is not in X18, which is the
 * system's there. The program puts a number in X18 and says at the end whether
 * it is still there: "x18 kept 1" for macOS, 0 for Linux, whose chain is X18. */
void putl(long v);

struct pair { long a, b; };

static long outer(long n)
{
	long sum = 0, calls = 0;
	struct pair p = { n, 2 * n };

	/* reads and writes the variables of outer */
	long add(long v) { calls++; sum += v; return sum; }

	/* arguments on the stack, of several sizes, and the chain beside them */
	long many(long a, long b, long c, long d, long e, long f, long g, long h,
	          char i, short j, int k, long l, struct pair q)
	{
		return add(a + b + c + d + e + f + g + h) + i + j + k + l + q.a + q.b + p.b;
	}

	/* a variadic one */
	long total(int count, ...)
	{
		__builtin_va_list ap;
		long t = 0;
		__builtin_va_start(ap, count);
		while (count-- > 0)
			t += __builtin_va_arg(ap, long);
		__builtin_va_end(ap);
		return add(t);
	}

	/* two levels down, and recursion through the chain */
	long deep(long depth)
	{
		long local = depth * 3;
		long inner(long x)
		{
			long innermost(long y) { return add(y + local) + p.a; }
			return x > 0 ? innermost(x) + inner(x - 1) : local;
		}
		return depth > 0 ? inner(depth) + deep(depth - 1) : sum;
	}

	putl(add(5));
	putl(many(1, 2, 3, 4, 5, 6, 7, 8, 'x', -300, 70000, 1L << 40, p));
	putl(total(5, 10L, 20L, 30L, 40L, 50L));
	putl(deep(4));
	putl(sum);
	return calls;
}

int main(void)
{
	long mark = 0x5ca1ab1e0ddba11, now;

	__asm__ volatile("mov x18, %0" : : "r"(mark));
	putl(outer(7));
	putl(outer(-3));
	{
		register long x18 __asm__("x18");
		now = x18;
	}
	putl(now == mark); /* x18 kept */
	return 0;
}
