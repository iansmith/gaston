/* The atomic builtins on a pointer to a function, plain, in a structure and in an array. */
extern int printf(const char *, ...);
typedef int (*fn)(int);
static int one(int x) { return x + 1; }
static int two(int x) { return x + 2; }
static struct { long pad; fn f; } s;
static fn v, a[3];
int main(void) {
	fn old, want = one;
	__atomic_store_n(&v, one, __ATOMIC_RELEASE);
	printf("%d\n", __atomic_load_n(&v, __ATOMIC_ACQUIRE)(10));
	old = __atomic_exchange_n(&v, two, __ATOMIC_SEQ_CST);
	printf("%d %d\n", old(10), v(10));
	printf("%d %d\n", __atomic_compare_exchange_n(&v, &want, one, 0, __ATOMIC_SEQ_CST, __ATOMIC_RELAXED), want == two);
	printf("%d %d\n", __atomic_compare_exchange_n(&v, &want, one, 0, __ATOMIC_SEQ_CST, __ATOMIC_RELAXED), v == one);
	__atomic_store_n(&s.f, two, 0);
	__atomic_store(&a[1], &s.f, 0);
	__atomic_load(&a[1], &old, 0);
	printf("%d %d\n", old == two, __sync_bool_compare_and_swap(&a[1], two, one));
	printf("%d %d\n", a[1](1), a[2] == 0);
	return 0;
}
