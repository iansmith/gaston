/* The second file of the program of link_main.c. */
int other_counter = 3;
int *other_pointer = &other_counter;
__thread int other_tls = 100;
int tentative_both;

const char *const other_names[] = { "one", "two", "three" };

static int local_same(void) { return 2; }

/* Hidden: the two files share it, and the program does not show it. */
__attribute__((visibility("hidden"))) int other_hidden(int x) { return x + local_same(); }

/* A definition that another would replace; there is no other. */
__attribute__((weak)) int other_weak(void) { return 9; }

int other_add(int a, int b) { return other_hidden(a) + b + other_counter + tentative_both; }
