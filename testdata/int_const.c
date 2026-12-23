/* Integer constant expressions where the parser needs their value: array
 * bounds, enumerators, bit-field widths, static assertions, designators. */
#include <stddef.h>
#include <stdio.h>

typedef unsigned long size;
struct rec { long a; char tag; long tail[3]; };
struct small { char c[3]; };
enum { A = 3, B = A << 2 | 1, C = B > 5 ? ~0 & 7 : -1, D, E = 'z' - 'A' + 1, F = -5 / 2, G = !A };
enum { BIG = (int)sizeof(struct rec), OFF = offsetof(struct rec, tail), CUT = (char)300, FROMFP = (int)2.9 };
static long table[] = { 1, 2, 3, 4, 5 };
static char name[] = "seven";
static struct rec recs[2];

#define ALIGN(n) (((n) + sizeof(size) - 1) & (size) ~(sizeof(size) - 1))
#define SPACE(n) (ALIGN(n) + ALIGN(sizeof(struct rec)))
#define COUNT(a) (sizeof(a) / sizeof((a)[0]))
#define CHECK(c) sizeof(struct { int check[(c) ? 1 : -1]; })

_Static_assert(sizeof(struct rec) == 5 * 8, "rec");
_Static_assert(ALIGN(9) == 16 && ALIGN(8) == 8, "align");
_Static_assert(&recs[0] != 0 && COUNT(table) == 5, "addresses");
_Static_assert((unsigned)-1 > 0 && -1 < 0, "signs");

static long bounds[SPACE(3 * sizeof(int)) / sizeof(long)];
static struct { unsigned lo : A + 1; unsigned hi : sizeof(int) * 2; } bits = { 15, 200 };
static const long by_letter['f' - 'a' + 1] = { ['c' - 'a'] = 3, [('f') - 'a'] = 6 };

/* The length of an array, by filling it: gaston and gcc agree on that even
 * where they do not on element sizes. */
#define FILL(a, n) do { long k; for (k = 0; k < (n); k++) (a)[k] = k; sum += (a)[(n) - 1]; } while (0)

static long locals(struct rec *p, long n)
{
	long sum = 0;
	char path[sizeof "/proc/self/task//comm" + 3 * sizeof(int)];
	long one[sizeof p->a / sizeof(long)];
	long member[sizeof(p->a) + sizeof n];
	enum { N = 4 };
	long shadow[N];
	{
		enum { N = 2 * A };
		long shadow[N + (sizeof(name) > 1)];
		FILL(shadow, N + 1);
	}
	FILL(shadow, N);
	FILL(path, (long)(sizeof "/proc/self/task//comm" + 12));
	FILL(one, 1);
	FILL(member, 16);
	return sum + (CHECK(sizeof(long) == 8) != 0) * 1000;
}

int main(void)
{
	bounds[SPACE(12) / 8 - 1] = 5;
	printf("%d %d %d %d %d %d %d\n", A, B, C, D, E, F, G);
	printf("%d %d %d %d\n", BIG, OFF, CUT, FROMFP);
	printf("%d %d\n", (int)bits.lo, (int)bits.hi);
	printf("%ld %ld %ld\n", by_letter[2], by_letter[5], by_letter[0]);
	printf("%d %d\n", (int)sizeof "abc", (int)(sizeof("a" "bc") + 1));
	printf("%ld\n", bounds[SPACE(12) / 8 - 1]);
	printf("%ld\n", locals(&recs[0], 1));
	switch (13) { case B: printf("B\n"); break; case sizeof(long) - 9 + 1: break; }
	return 0;
}
