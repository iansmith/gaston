// A function goes into the section its attribute names, whatever the name is:
// the section holds code because a function is in it, not because its name
// begins with ".text". Calls into, out of and inside such sections, their
// addresses in data, and what the functions refer to.
int printf(const char *, ...);

__attribute__((section("mysec"))) int g(int x) { return x + 1; }
__attribute__((section(".init.text"))) int h(int x) { return x + 2; }
__attribute__((section(".text.hot"))) int k(int x) { return x + 3; }

// A static function in the same section, declared with the attribute first.
static int twice(int x) __attribute__((section("mysec")));
static int twice(int x) { return g(x) * 2; }

// Recursion, a string, a static object and a switch in a section of its own.
__attribute__((section("other"))) int rec(int n) { return n ? n + rec(n - 1) : 0; }
__attribute__((section("other"))) const char *name(int n) {
	static int calls;
	calls++;
	switch (n) {
	case 0: return "zero";
	case 1: return "one";
	case 2: return "two";
	case 3: return "three";
	case 7: return calls > 4 ? "seven, late" : "seven";
	}
	return "many";
}

// The attribute on a declaration after the definition's own declaration.
int late(int x);
int late(int x) __attribute__((section(".exit.text")));
int late(int x) { return h(x) - k(x); }

__attribute__((section("weaksec"), weak)) int w(void) { return 5; }

int (*table[])(int) = { g, h, k, twice, rec, late };

int main(void) {
	printf("%d %d %d %d\n", g(1), h(1), k(1), twice(1));
	printf("%d %s %s %s %s\n", rec(10), name(0), name(3), name(5), name(7));
	name(1); name(2);
	printf("%s %d %d\n", name(7), late(4), w());
	int sum = 0;
	for (int i = 0; i < 6; i++)
		sum += table[i](i);
	printf("%d\n", sum);
	return 0;
}
