/* -finstrument-functions (GAST-152): every function calls a hook of the
   program's as it starts and as it ends. The hooks are the program's own;
   no library has them. Prints runtime_hooks.want. */
int printf(const char *, ...);

#define QUIET __attribute__((no_instrument_function))

int leaf(int x);
int twice(int x);
int main(void);

static int depth;

QUIET static const char *named(void *fn)
{
	return fn == (void *)leaf ? "leaf" : fn == (void *)twice ? "twice" : fn == (void *)main ? "main" : "another";
}

QUIET void __cyg_profile_func_enter(void *fn, void *from)
{
	printf("%*s> %s%s\n", 2 * depth++, "", named(fn), from ? "" : ", from nowhere");
}

QUIET void __cyg_profile_func_exit(void *fn, void *from)
{
	printf("%*s< %s%s\n", 2 * --depth, "", named(fn), from ? "" : ", from nowhere");
}

__attribute__((noinline)) int leaf(int x) { return x + 1; }

__attribute__((noinline)) int twice(int x)
{
	if (x > 100)
		return leaf(x); /* each way out reports */
	return leaf(x) + leaf(x + 1);
}

QUIET __attribute__((noinline)) static int unseen(int x) { return twice(x) - 1; }

int main(void)
{
	printf("%d\n", twice(1) + unseen(200));
	return 0;
}
