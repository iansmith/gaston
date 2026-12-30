/* C between two pieces of C++ (GAST-160): unwind_throw.cc calls through(),
 * which calls back into it four frames further in, and what is called there
 * throws. The exception passes through every frame of this file, one of each
 * shape that a frame has: plain, with arguments on the stack, with an array
 * of variable length, with alloca, and aligned to more than 16 bytes. */
void *memset(void *, int, unsigned long);

typedef int callback(int);

static int sum(const char *p, int n)
{
	int s = 0;
	for (int i = 0; i < n; i++)
		s += p[i];
	return s;
}

static int aligned(callback *f, int n)
{
	_Alignas(64) char block[64];
	memset(block, 1, sizeof block);
	return f(n) + sum(block, sizeof block) + (int)((unsigned long)block & 63);
}

static int allocated(callback *f, int n)
{
	char *p = __builtin_alloca(n * 24 + 8);
	memset(p, 1, n * 24 + 8);
	return aligned(f, n) + sum(p, n * 24 + 8);
}

static int variable(callback *f, int n)
{
	char v[n * 40 + 1];
	memset(v, 1, sizeof v);
	return allocated(f, n) + sum(v, sizeof v);
}

static int many(int a, int b, int c, int d, int e, int f, int g, int h, long i, long j, callback *call, int n)
{
	long big[100];
	for (int k = 0; k < 100; k++)
		big[k] = a + b + c + d + e + f + g + h + i + j + k;
	return variable(call, n) + (int)big[99];
}

int through(callback *f, int n)
{
	return many(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, f, n) + 1;
}
