/* One of each thing that a linker for macOS reads of an object file, for
   TestMacOSReadObject (macld_test.go). gaston and clang both compile it. */
extern int printf(const char *, ...);
extern int ext_var;
extern int weak_ref(void) __attribute__((weak));
int common_one;
int arr[10] = {1, 2, 3};
int *into = &arr[3];
int *before = &arr[0] - 2;
static int counter;
__attribute__((weak)) int weak_def(void) { return 1; }
__attribute__((visibility("hidden"))) int hidden_def(void) { return 2; }
const char *const names[] = {"one", "two"};
int (*const fns[])(void) = {weak_def, hidden_def};
double dbl(void) { return 3.25; }
static int local_fn(int x) { static int calls; return x + ++calls + counter; }
int main(void) {
	printf("%s %d\n", names[1], arr[2] + ext_var + local_fn(1));
	if (weak_ref) return weak_ref();
	return *(into + 1) + common_one + fns[0]();
}
