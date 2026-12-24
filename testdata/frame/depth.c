/* The frame of a function in the shape of an interpreter loop: a switch in a
   loop, a jump through a table of labels at the end of each case, and in each
   case a few values that are gone at its end. The function calls itself, and
   the program says how far apart two of its frames are, as a bound: the
   variables of the cases take 1,600 bytes, and gcc -O0 needs 1,104. */
#include <stdio.h>

struct val { long tag; long num; };

static struct val mk(long tag, long num) { struct val v = { tag, num }; return v; }
static long weight(struct val v) { return v.tag * 3 + v.num; }

static char *outer_frame;
static long distance;

#define CASES(X) X(0) X(1) X(2) X(3) X(4) X(5) X(6) X(7) X(8) X(9) X(10) X(11) X(12) X(13) X(14) X(15) \
	X(16) X(17) X(18) X(19) X(20) X(21) X(22) X(23) X(24) X(25) X(26) X(27) X(28) X(29) X(30) X(31) \
	X(32) X(33) X(34) X(35) X(36) X(37) X(38) X(39) X(40) X(41) X(42) X(43) X(44) X(45) X(46) X(47) \
	X(48) X(49) X(50) X(51) X(52) X(53) X(54) X(55) X(56) X(57) X(58) X(59) X(60) X(61) X(62) X(63)

static long interp(const unsigned char *pc, long acc, int depth)
{
#define LABEL(n) &&op_##n,
	static const void *const table[] = { CASES(LABEL) };
	char *here = __builtin_frame_address(0);
	if (depth == 1)
		outer_frame = here;
	else if (depth == 2)
		distance = outer_frame - here;

	for (;;) {
		switch (*pc++) {
#define CASE(n) \
		case n: op_##n: { \
			struct val v = mk(acc + n, acc * (n + 1)); \
			long t = (acc + n) * (acc - n) + (acc << (n & 7)) - (acc >> (n & 3)) + n * 31; \
			acc = (t ^ weight(v)) + weight(mk(t & 0xff, n)) * (n & 1 ? 3 : 5) + (t > acc ? t - acc : acc - t) % 1009; \
			if (n == 63) \
				return acc; \
			if (n == 62 && depth < 3) \
				acc += interp(pc, acc & 0xffff, depth + 1) & 0xffff; \
			if (n & 1) \
				goto *table[*pc++]; \
			break; \
		}
		CASES(CASE)
		}
	}
}

int main(void)
{
	static const unsigned char code[] = { 3, 14, 15, 9, 2, 6, 5, 35, 8, 62, 7, 9, 32, 38, 46, 26, 43, 63 };
	printf("%ld\n", interp(code, 1, 1));
	printf("frames less than 2500 bytes apart: %s\n", distance > 0 && distance < 2500 ? "yes" : "no");
	return 0;
}
