/* A program for TestMacOSResolve (macld_test.go): each symbol that it does
   not define is found in another place of the SDK that the test has
   (testdata/mac/ld/sdk), or in an archive. */
extern int printf(const char *, ...);
extern double sin(double);
extern int deep_down(void);
extern int public_fn(void), public_inner_fn(void), tiny_fn(void);
extern int weak_in_libc(void) __attribute__((weak));
extern void *fopen_(const char *, const char *) __asm("_fopen$DARWIN_EXTSN");
extern int from_first(int);
extern char _mh_execute_header;
int defined_here = 4;
static int local_one(void) { return 1; }
int main(void) {
	printf("%d %p\n", from_first(local_one()) + deep_down() + public_fn() + public_inner_fn() + tiny_fn(), fopen_("a", "r"));
	if (weak_in_libc) weak_in_libc();
	return sin(0.5) > 0 && &_mh_execute_header != 0;
}
