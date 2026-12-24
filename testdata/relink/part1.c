struct reg {
	const char *name;
	int (*fn)(int);
};

static const char *const names[] = {"alpha", "beta", "shared text"};
static int counts[4] = {1, 2, 3, 4};
static int zeros[8];
static int helper(int x) { return x * 2; }
static int second(int x) { return x * 3; }

__attribute__((weak)) int weakly(void) { return 10; }
__attribute__((weak)) int only_weak(void) { return 11; }
__attribute__((visibility("hidden"))) int hidden_fn(int x) { return x + 100; }
__attribute__((visibility("protected"))) int protected_fn(int x) { return x + 200; }
__attribute__((visibility("hidden"))) int hidden_value = 1000;

int shared_count;
int big_common[2];
int ctor_order;
_Thread_local int tl1 = 5;
_Thread_local int tl_zero;

static const struct reg r1 __attribute__((section("reg"), used)) = {"helper", helper};
static const struct reg r2 __attribute__((section("reg"), used)) = {"hidden", hidden_fn};

static void __attribute__((constructor)) init(void) { ctor_order = ctor_order * 10 + 1; }

int part1_sum(void) {
	int s = 0;
	zeros[1] = 7;
	for (int i = 0; i < 4; i++)
		s += helper(counts[i]) + second(zeros[i]);
	return s + weakly();
}

const char *part1_name(int i) { return names[i]; }
