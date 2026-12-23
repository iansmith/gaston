int printf(const char *, ...);
static int calls;
static int *get(int *p) { calls++; return p; }
int main(void) {
	int x = 1, *p = &x, *null = 0; void *vp = &x;
	printf("%d %d %d\n", __builtin_expect(p, 1) != 0, __builtin_expect(null, 0) != 0, (int)sizeof __builtin_expect(p, 1));
	if (__builtin_expect(get(p), 1)) printf("taken %d\n", calls);
	if (!__builtin_expect(get(null), 0)) printf("null %d\n", calls);
	printf("%d %d\n", __builtin_expect(vp, 1) == (long)vp, __builtin_expect_with_probability(p, 1, 0.9) == (long)p);
	while (__builtin_expect(p, 1)) { p = 0; printf("loop\n"); }
	return 0;
}
