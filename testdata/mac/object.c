/* One of each thing that an object file for macOS says otherwise than one for
 * Linux: TestMacOSObjectFile lists its sections, symbols and relocations. */
int printf(const char *, ...);
extern int other;
int counter = 5;
static int hidden_count;
int zeroed[100];
const char *names[] = { "one", "two" };
const char *const fixed[] = { "three", "one" };
static const int table[] = { 1, 2, 3 };
const double pi = 3.14159;
__attribute__((visibility("hidden"))) int secret = 9;
__attribute__((weak)) int maybe(void) { return 1; }
extern int absent(void) __attribute__((weak));
static int twice(int x) { return 2 * x + table[1]; }
int (*fp)(int) = twice;
int *where = &zeroed[7];
unsigned short wide[] = { 1, 2 };
int renamed(int) __asm("_plain");
extern int verbatim_var __asm__("verbatim");
static void *jump(int i)
{
	static void *const to[] = { &&first, &&second };
first:
	return to[i & 1];
second:
	return to[0];
}
int main(int argc, char **argv)
{
	hidden_count += other;
	printf("hello, %s %d %f\n", names[argc & 1], twice(counter) + hidden_count + secret + maybe(), pi);
	if (absent) absent();
	if (jump(argc)) verbatim_var = renamed(argc);
	return L"wide"[1] + "a\0b"[2] + fixed[1][0];
}
