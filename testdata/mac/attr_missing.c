// A function and a variable that no library has where the program runs
// (GAST-151). Each is referred to weakly, so the program starts all the same,
// and their addresses are null. On Linux, where the attribute is "weak", it
// prints the same.
#ifdef __APPLE__
#define MAY_BE_MISSING __attribute__((weak_import))
#else
#define MAY_BE_MISSING __attribute__((weak))
#endif

int printf(const char *, ...);

extern int never_there(int) MAY_BE_MISSING;
extern int never_there_number MAY_BE_MISSING;
extern int puts(const char *) MAY_BE_MISSING;

int main(void) {
	printf("missing function: %d\n", never_there ? never_there(1) : -1);
	printf("missing variable: %d\n", &never_there_number ? never_there_number : -1);
	printf("there: %d\n", puts != 0);
	return 0;
}
