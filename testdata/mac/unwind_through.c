/* C between two pieces of C++ (GAST-160): unwind_throw.cc calls through(),
 * which calls back into it four frames further in, and what is called there
 * throws. The exception passes through every frame of this file, one of each
 * shape that a frame has: plain, with arguments on the stack, large, with an
 * array of variable length, with alloca, aligned to more than 16 bytes, and
 * with nothing in it but the two registers of every frame. */
void *memset(void *, int, unsigned long);

typedef int callback(int);

static callback *called;
static int with, result;

void unwind_calls(void)
{
	result = called(with);
}

/* Nothing is in the frame of bare() but the two registers of every frame:
 * the call is one of assembly, which leaves no result to keep. Such a frame
 * is the one that gaston has as clang has it. */
static void bare(void)
{
	__asm__("bl _unwind_calls" : : : "x0", "x1", "x2", "x3", "x4", "x5", "x6", "x7", "x8", "x9", "x10", "x11", "x12",
		"x13", "x14", "x15", "x16", "x17", "x30", "v0", "v1", "v2", "v3", "v4", "v5", "v6", "v7", "v16", "v17", "v18",
		"v19", "v20", "v21", "v22", "v23", "v24", "v25", "v26", "v27", "v28", "v29", "v30", "v31", "cc", "memory");
}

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
	called = f;
	with = n;
	bare();
	return result + sum(block, sizeof block) + (int)((unsigned long)block & 63);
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

static int large(callback *f, int n)
{
	char far[70000];
	far[0] = far[69999] = 1;
	return variable(f, n) + far[0] + far[69999] - 2;
}

static int many(int a, int b, int c, int d, int e, int f, int g, int h, long i, long j, callback *call, int n)
{
	long big[100];
	for (int k = 0; k < 100; k++)
		big[k] = a + b + c + d + e + f + g + h + i + j + k;
	return large(call, n) + (int)big[99];
}

int through(callback *f, int n)
{
	return many(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, f, n) + 1;
}
