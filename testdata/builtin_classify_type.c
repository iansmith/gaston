/* __builtin_classify_type answers with gcc's type class, without evaluating
 * its argument. */
extern int printf(const char *fmt, ...);

struct s { int a; } s;
union u { int a; } u;
enum e { A } e;
int arr[3];
int calls;
double next(void) { return ++calls; }

int main(void) {
    char c = 0;
    long l = 0;
    float f = 0;
    int *p = 0;
    printf("%d %d %d\n", __builtin_classify_type(c), __builtin_classify_type(l),
           __builtin_classify_type(e));
    printf("%d %d %d\n", __builtin_classify_type(f), __builtin_classify_type(next()),
           calls);
    printf("%d %d %d\n", __builtin_classify_type(p), __builtin_classify_type(arr),
           __builtin_classify_type("x"));
    printf("%d %d\n", __builtin_classify_type(s), __builtin_classify_type(u));
    return 0;
}
