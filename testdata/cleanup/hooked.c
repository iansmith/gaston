/* A cleanup and the hooks of -finstrument-functions: the cleanups of a
   function run before its exit hook, after the value it returns is taken. */
#include <stdio.h>

#define QUIET __attribute__((no_instrument_function))

int work(int x);
int main(void) QUIET;

QUIET void __cyg_profile_func_enter(void *fn, void *site) { printf("enter %s\n", fn == (void *)work ? "work" : "other"); }
QUIET void __cyg_profile_func_exit(void *fn, void *site) { printf("exit %s\n", fn == (void *)work ? "work" : "other"); }
QUIET static void done(int *p) { printf("cleanup %d\n", *p); *p = 0; }

int work(int x)
{
	int v __attribute__((cleanup(done))) = x * 2;
	{
		int w __attribute__((cleanup(done))) = x * 3;
		if (x > 1)
			return v + w;
	}
	return v;
}

int main(void)
{
	printf("%d\n", work(1));
	printf("%d\n", work(2));
	return 0;
}
