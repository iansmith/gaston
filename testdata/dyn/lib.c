int printf(const char *, ...);
int counter = 1;
extern int alias_of_counter __attribute__((weak, alias("counter")));
static int priv = 100;
const char *names[] = { "zero", "one" };
const int table[4] = { 1, 2, 3, 4 };
__thread int tv = 3;
static __thread int ts = 9;
static __thread char zeros[40];
__attribute__((visibility("hidden"))) __thread int th = 5;
int hook(int);
int common_here;
__attribute__((visibility("hidden"))) int hidden(void) { return th + zeros[3]; }
__attribute__((weak)) int weak_in_both(void) { return 2; }
__attribute__((visibility("protected"))) int guarded(void) { return 1000; }

__attribute__((constructor)) static void in(void)
{
	common_here = 77;
	printf("constructor %d %d %d\n", ts, tv, hidden());
}

__attribute__((destructor)) static void out(void) { printf("destructor\n"); }

int next(int x)
{
	counter += x;
	ts++;
	return hook(counter) + priv;
}

int *tv_address(void) { return &tv; }
int from_library(void) { return weak_in_both() + guarded(); }
