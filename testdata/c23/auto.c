/* C23: auto without a type takes that of the initializer. */
#include <stdio.h>
#include <string.h>

struct point { int x; double y; };

auto count = 3L;
static auto ratio = 1.25f;
const auto name = "static";
auto table = (short[]){7, 8, 9};
thread_local auto each = 'c';
static auto where = &count;
auto last = sizeof(count) + 1;

static struct point make(int x) { return (struct point){x, x / 2.0}; }
static int twice(int x) { return 2 * x; }

int next(void) {
	static auto calls = 10;
	return calls++;
}

int main(void) {
	auto p = make(5);
	auto q = &p;
	auto f = twice;
	auto const k = f(21);
	register auto r = 1u;
	auto wide = 1 ? 2 : 3.5;
	auto big = 0x100000000;
	auto s = "local";
	auto arr = (int[3]){1, 2, 3};
	auto null = nullptr;
	auto inner = ({ int inner = 4; inner * 2; });
	int n = 5, v[n];
	auto pv = &v;
	auto int typed = 6;
	int auto also = 7;

	q->x++;
	arr[1] = 20;
	(*pv)[4] = 44;
	printf("%d %g %d %zu\n", p.x, p.y, k, sizeof p);
	printf("%ld %g %s %d %d %d %lu\n", *where, ratio, name, table[2], each, r, last);
	printf("%g %lx %s %d %d %d\n", wide, big, s, arr[1], null == nullptr, inner);
	printf("%zu %zu %d %d %d\n", sizeof *pv, sizeof wide, v[4], typed, also);
	next();
	for (auto i = strlen(s); i > 3; i--)
		printf("%zu ", i);
	printf("%d\n", next());
	return 0;
}
