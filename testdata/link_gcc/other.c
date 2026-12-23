int shared = 10;
int common_like;
const int limits[4] = { 5, 6, 7, 8 };
__thread int thread_init = 21;
__thread long thread_zero;
long far_array[5000];
struct quad { long a, b; } quad __attribute__((aligned(16))) = { 100, 200 };
int twice(int x) { return 2 * x; }
