// __builtin_object_size of a null pointer constant: no object is known, so
// the answer is (size_t)-1 for the largest size and 0 for the smallest.
int printf(const char *, ...);
char *a;
long b;
int main(void) {
	b = __builtin_object_size(0, 0);
	printf("%ld %ld %ld %ld\n", b, (long)__builtin_object_size(0, 1), (long)__builtin_object_size((void *)0, 2), (long)__builtin_object_size(0, 3));
	printf("%ld %ld %ld %ld\n", (long)__builtin_dynamic_object_size(0, 0), (long)__builtin_dynamic_object_size((char *)0, 1),
	       (long)__builtin_dynamic_object_size(0L, 2), (long)__builtin_dynamic_object_size((void *)0, 3));
	b = __builtin_object_size(a, 0);
	printf("%ld\n", b);
	return 0;
}
