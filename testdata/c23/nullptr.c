/* C23: nullptr, a constant of the type nullptr_t. */
#include <stdarg.h>
#include <stddef.h>
#include <stdio.h>
#include <string.h>

#define KIND(x) _Generic((x), nullptr_t: 1, void *: 2, int: 3, char *: 4, default: 5)

int *gp = nullptr;
int (*gf)(void) = nullptr;
nullptr_t gn = nullptr, gz = 0, gv = (void *)0, ge = {};
bool gb = nullptr, gnot = !nullptr;
struct { char c; nullptr_t n; char *p; } gs = {1, nullptr, nullptr};
char *names[] = {"a", nullptr, "b", nullptr};
_Static_assert(sizeof nullptr == sizeof(void *) && alignof(nullptr_t) == alignof(void *));


static int takes(nullptr_t n, char *p) { return n == p; }
static nullptr_t gives(int *calls) { ++*calls; return nullptr; }

static int count(const char *first, ...) {
	va_list ap;
	int n = 0;
	va_start(ap);
	for (const char *s = first; s != nullptr; s = va_arg(ap, const char *))
		n++;
	va_end(ap);
	return n;
}

int main() {
	int calls = 0, x = 4, *p = &x;
	nullptr_t n = nullptr, zero;
	memset(&n, 0, sizeof n);
	zero = n;
	n = 0;
	const nullptr_t cn = zero;
	printf("%d %d %d %d %d\n", gp == nullptr, gf == nullptr, gn == gz && gv == ge, gb, gnot);
	printf("%d %d %d\n", gs.n == gs.p, names[1] == nullptr, names[2] != nullptr);
	printf("%d %d %d %d %d %d\n", KIND(nullptr), KIND((void *)nullptr), KIND(x ? nullptr : names[0]),
		KIND(x ? (void *)0 : nullptr), KIND(x ? nullptr : n), KIND((x, nullptr)));
	printf("%d %d %d\n", takes(nullptr, nullptr), takes(0, names[0]), takes(n, names[1]));
	printf("%d %d\n", count("a", "b", "c", nullptr), count(nullptr));
	p = x ? nullptr : p;
	printf("%d %d\n", p == nullptr, p == n);
	p = x ? &x : cn;
	printf("%d\n", *p);
	if (nullptr || n || gives(&calls))
		printf("true\n");
	for (; nullptr;)
		printf("loop\n");
	p = gives(&calls);
	bool b = gives(&calls), c = (bool)nullptr;
	printf("%d %d %d %d %d\n", calls, p == nullptr, b, c, n ? 1 : 2);
	auto void *q = (void *)gives(&calls);
	(void)nullptr;
	printf("%d %lu\n", calls, (unsigned long)q);
	if (x == 5)
		unreachable();
	return n == nullptr ? 0 : 1;
}
