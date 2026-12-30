// C++ on both sides of C (GAST-160): main calls through() of
// unwind_through.c, which calls thrower() back, and thrower() throws to the
// catch in caught(). Every frame between them is a C compiler's. The file
// needs no header, so that clang compiles it where no SDK is.
extern "C" int printf(const char *, ...);
extern "C" int through(int (*f)(int), int n);

struct Guard {
	const char *name;
	~Guard() { printf("the destructor of %s runs\n", name); }
};

extern "C" int thrower(int n)
{
	Guard g{"the thrower's"};
	if (n > 2)
		throw n * 100;
	return n;
}

// kept stays in registers that a function keeps for its caller, where an
// optimizing compiler has it: the unwinder has to bring them back.
static int caught(int n)
{
	long kept[6] = {n + 1, n + 2, n + 3, n + 4, n + 5, n + 6};
	int local = 40 + n;
	try {
		Guard g{"main's"};
		printf("through: %d\n", through(thrower, n));
	} catch (int thrown) {
		printf("caught: %d\n", thrown);
		local++;
	}
	long sum = 0;
	for (long k : kept)
		sum += k;
	return local + (int)sum;
}

int main()
{
	printf("%d\n", caught(1));
	printf("%d\n", caught(5));
	printf("%d\n", caught(2));
	return 0;
}
