struct reg {
	const char *name;
	int (*fn)(int);
};

static const char *const names[] = {"alpha", "delta", "shared text"};
static int counts[4] = {10, 20, 30, 40};
static int zeros[8];
static int helper(int x) { return x * 5; }
static int second(int x) { return x * 7; }

int weakly(void) { return 20; }
extern int hidden_fn(int), protected_fn(int);
extern int hidden_value __attribute__((visibility("hidden")));
int hidden_user(void) { return hidden_fn(1) + protected_fn(1) + hidden_value; }

int shared_count;
int big_common[6];
extern int ctor_order;
extern _Thread_local int tl1, tl_zero;
_Thread_local int tl2 = 9;
int tl_sum(void) { return tl1 + tl2 + tl_zero; }

static const struct reg r3 __attribute__((section("reg"), used)) = {"second", second};

static void __attribute__((constructor)) init(void) { ctor_order = ctor_order * 10 + 2; }

extern int from_member(int);
int member_user(void) { return from_member(4); }

int part2_sum(void) {
	int s = 0;
	zeros[2] = 1;
	for (int i = 0; i < 4; i++)
		s += helper(counts[i]) + second(zeros[i]);
	return s;
}

const char *part2_name(int i) { return names[i]; }
