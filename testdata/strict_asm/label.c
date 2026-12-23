int f(void)
{
	int x __asm__("actual");
	static int y __asm__("other");
	return 0;
}
int g(void) __asm__("one");
int g(void) __asm__("two");
int h(void) __asm__("");
typedef int t __asm__("three");
