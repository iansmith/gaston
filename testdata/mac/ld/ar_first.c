int shared_counter = 10;
int from_first(int x) { return x + shared_counter; }
__attribute__((weak)) int weakly(void) { return 1; }
__attribute__((visibility("hidden"))) int hidden_helper(void) { return 2; }
static int not_seen(void) { return 3; }
int tentative_one;
int uses(void) { return not_seen(); }
