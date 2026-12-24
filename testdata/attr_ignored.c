// What gcc ignores with a warning: an asm label on an automatic variable,
// which has no symbol to name, and an attribute of functions (constructor,
// destructor, gnu_inline, returns_twice) on something that is not a function.
// The declarations mean what they mean without them.
int printf(const char *, ...);

int counter __attribute__((constructor)) = 5;
int *where __attribute__((destructor(200))) = &counter;
int foo = 100, n = 40;

static int ran = 30;

typedef int word __attribute__((destructor));
struct pair {
	int a __attribute__((constructor));
	word b;
	int (*f)(int) __attribute__((returns_twice));
};
union either { long l __attribute__((destructor)); char c; };

static int twice(int x __attribute__((constructor))) { return 2 * x; }

int main(void)
{
	int x __asm__("foo") = 1; // not the variable foo
	int a[2] __asm__("counter") = {2, 3};
	struct pair p __asm__("p") = {4, 5, twice};
	int local __attribute__((constructor)) = 7;
	static int kept __attribute__((destructor)) = 9;
	int plain __attribute__((gnu_inline)) = 11;

	for (int i __asm__("n") = 0; i < 2; i++)
		x += a[i];
	{
		int x __asm__("ran") = 50; // nor the variable ran
		local += x;
	}
	union either e = {.l = 6};
	printf("%d %d %d %d\n", x, foo, n, ran);
	printf("%d %d %d %d\n", counter, *where, p.a + p.b, p.f(local));
	printf("%d %d %d %d\n", kept, plain, (int)e.l, (int)sizeof(struct pair));
	return 0;
}
