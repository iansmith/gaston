/* A library for TestMacOSDylib (macld_test.go). */
extern int inner_fn(void);
int lib_fn(int x) { return x + inner_fn(); }
int lib_var = 7;
__attribute__((weak)) int lib_weak(void) { return 1; }
__thread int lib_tls = 3;
__attribute__((visibility("hidden"))) int lib_hidden(void) { return 2; }
static int lib_static(void) { return 3; }
int lib_uses(void) { return lib_static() + lib_hidden(); }
int lib_a_name_that_shares_its_start(void) { return 1; }
int lib_a_name_that_shares_more_of_it(void) { return 2; }
