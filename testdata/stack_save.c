// __builtin_stack_save and __builtin_stack_restore: the stack pointer, and
// what alloca took since it was saved given back.
// __builtin_extract_return_addr and __builtin_frob_return_addr: the argument,
// on a machine without pointer authentication.
int printf(const char *, ...);
void *memset(void *, int, unsigned long);
static long sum;
static void use(char *p, int n) { memset(p, n, n); sum += p[n - 1]; }
static void *ret(void *c) { return __builtin_extract_return_addr(c); }
static void *frob(void *c) { return __builtin_frob_return_addr(c); }
static long ten(int a, int b, int c, int d, int e, int f, int g, int h, long i, long j) { return a + b + c + d + e + f + g + h + i + j; }
// With variable length arrays, whose blocks save and restore the stack
// pointer themselves, and a call that has arguments on the stack.
static long mixed(int n) {
	long total = 0, local = 7;
	for (int i = 0; i < 20000; i++) {
		void *sp = __builtin_stack_save();
		{
			char v[n + i % 7];
			use(v, n);
			total += sizeof v;
		}
		char w[n * 1000];
		char *p = __builtin_alloca(30000);
		use(p, 50);
		use(w, 60);
		__builtin_stack_restore(sp);
		total += ten(1, 2, 3, 4, 5, 6, 7, 8, local, i);
	}
	return total + local;
}
int main(void) {
	char here;
	// Without the restore this takes 100000 * 64 KiB of stack.
	for (int i = 0; i < 100000; i++) {
		void *sp = __builtin_stack_save();
		char *p = __builtin_alloca(65536);
		use(p, 1 + i % 100);
		__builtin_stack_restore(sp);
	}
	void *a = __builtin_stack_save();
	char *q = __builtin_alloca(100);
	void *b = __builtin_stack_save();
	__builtin_stack_restore(a);
	void *c = __builtin_stack_save();
	printf("%ld %d %d %d\n", sum, a == c, (char *)a - (char *)b >= 100, (char *)a <= &here);
	printf("%d %d %d\n", ret(&here) == (void *)&here, frob(&sum) == (void *)&sum,
	       __builtin_extract_return_addr(__builtin_return_address(0)) == __builtin_return_address(0));
	printf("%ld\n", mixed(9));
	(void)q;
	return 0;
}
