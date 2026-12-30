// C++ on both sides of C (GAST-160): main calls through() of
// unwind_through.c, which calls thrower() back, and thrower() throws to the
// catch in main. Every frame between them is a C compiler's.
#include <cstdio>
#include <stdexcept>

extern "C" int through(int (*f)(int), int n);

struct Guard {
	const char *name;
	~Guard() { std::printf("the destructor of %s runs\n", name); }
};

extern "C" int thrower(int n)
{
	Guard g{"the thrower's"};
	if (n > 2)
		throw std::runtime_error("thrown through C");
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
		std::printf("through: %d\n", through(thrower, n));
	} catch (const std::exception &e) {
		std::printf("caught: %s\n", e.what());
		local++;
	}
	long sum = 0;
	for (long k : kept)
		sum += k;
	return local + (int)sum;
}

int main()
{
	std::printf("%d\n", caught(1));
	std::printf("%d\n", caught(5));
	std::printf("%d\n", caught(2));
	return 0;
}
