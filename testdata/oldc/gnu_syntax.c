/* GNU C that ISO C does not have. gnu_syntax.pedantic lists what a pedantic
   gcc says of it, line by line; nothing is said of what __extension__ marks. */
#include <stdio.h>

struct empty { };
union nothing { };
struct unnamed { int : 3; };
struct tail { int n; int d[0]; };
enum later;
enum later *forward;
enum later { ONE = 1 };
enum wide { BIG = 0x100000000 };
static int zero[0];
static int filled[6] = { [1 ... 3] = 7, [5] = 9 };
static int cleared[2] = { };
static __int128 big = 1;
;
__extension__ static __int128 quiet[0];
struct flex { int n; int d[]; };
struct holds { int k; struct flex f; };
static struct flex pair[2];
_Static_assert(sizeof(int) == 4);

static const char *name(void) { return __FUNCTION__; }
static const char *pretty(void) { return __PRETTY_FUNCTION__; }

static int pick(int i)
{
	static void *to[] = { &&first, &&second };
	goto *to[i];
first:
	return 10;
second:
	return 20;
}

static void labels(int x, int *r)
{
	switch (x) {
	case 1:
		int y = 5;
		*r = y;
		break;
	default:
	}
	if (x == 2)
		goto out;
	*r += 100;
out:
}

int main(void)
{
	int r = 1;
	enum later one = ONE;

	forward = &one;
	printf("%d %d %d %d\n", (int)sizeof(struct empty), (int)sizeof(union nothing),
		(int)sizeof(struct unnamed), (int)sizeof(struct tail));
	printf("%d %d %d\n", (int)sizeof zero, (int)sizeof(int[0]), (int)sizeof quiet);
	printf("%d %d %d %d %d %d\n", filled[0], filled[1], filled[2], filled[3], filled[4], filled[5]);
	printf("%d %d\n", cleared[0], cleared[1]);
	printf("%d %d %d\n", *forward, (int)sizeof(enum wide), (int)(BIG >> 32));
	printf("%d\n", (int)(big << 100 >> 98));
	printf("%s %s\n", name(), pretty());
	printf("%d %d\n", pick(0), pick(1));
	labels(1, &r);
	printf("%d\n", r);
	labels(2, &r);
	printf("%d\n", r);
	labels(3, &r);
	printf("%d\n", r);
	printf("%d %d\n", (r - r) ?: 4, r ?: 4);
	printf("%d\n", ({ int t = r; t * 2; }));
	printf("%d\n", __extension__ ({ int t = r; t + 1; }));
	printf("%d %d %d\n", "\e"[0], '\E', "\("[0]);
	printf("%d %d %d\n", (int)sizeof(struct holds), (int)sizeof pair, (int)_Alignof(r));
	return 0;
}
