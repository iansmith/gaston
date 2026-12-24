/* The long double forms of gcc's rounding functions and of its power, with
   values that a double does not hold, and __builtin_memcmp_eq. */
int printf(const char *, ...);
void *memcpy(void *, const void *, unsigned long);

static void show(long double x)
{
	unsigned long w[2] = { 0, 0 };
	memcpy(w, &x, sizeof x);
	printf(" %lx:%lx", w[1], w[0]);
}

/* 2^53 + 1/2 and 2^62 + 1 - 2^-40 need more than the 53 bits of a double. */
#define A 9007199254740992.5L
#define B (0x1p62L + 1 - 0x1p-40L)
#define ROUND(x) { __builtin_lfloorl(x), __builtin_lceill(x), __builtin_llfloorl(x), __builtin_llceill(x), __builtin_lroundl(x), __builtin_lfloorl(-(x)), __builtin_lceill(-(x)), __builtin_lroundl(-(x)) }
static long constants[][8] = { ROUND(A), ROUND(B), ROUND(2147483647.75L), ROUND(0x1p-16000L) };
static int ints[] = { __builtin_ifloorl(2147483647.99999999999999999L), __builtin_iceill(-2147483648.99999999999999999L), __builtin_iroundl(0.49999999999999999999999L) };
static long double powers[] = { __builtin_powil(1.1L, 10), __builtin_powil(1.1L, -10), __builtin_powil(3, 300), __builtin_powil(2, -16494), __builtin_powil(-0.0L, -3), __builtin_powil(1.0000001L, 2147483647), __builtin_powil(10, 5000), __builtin_powil(7, 0) };

int main(void)
{
	static const long double values[] = { A, B, 2147483647.75L, 0x1p-16000L, 1e4000L, __builtin_nanl("") };
	for (unsigned i = 0; i < sizeof values / sizeof *values; i++) {
		volatile long double x = values[i];
		long run[] = ROUND(x);
		for (int j = 0; j < 8; j++) {
			if ((j == 4 || j == 7) && i > 3)
				continue; /* lroundl is the library's: any result out of range */
			printf(" %ld", run[j]);
			if (i < 4)
				printf("%s", run[j] == constants[i][j] ? "" : "!");
		}
		printf(" %d %d\n", __builtin_ifloorl(x), __builtin_iceill(-x));
	}
	printf("%d %d %d\n", ints[0], ints[1], ints[2]);
	for (unsigned i = 0; i < sizeof powers / sizeof *powers; i++)
		show(powers[i]);
	printf("\n");
	static const int n[] = { 0, 1, 2, -1, 10, -10, 1023, -2147483647 - 1 };
	static const long double bases[] = { 1.1L, -0.3L, 3, 0, -0.0L };
	for (unsigned i = 0; i < sizeof bases / sizeof *bases; i++) {
		volatile long double x = bases[i];
		for (unsigned j = 0; j < sizeof n / sizeof *n; j++) {
			volatile int e = n[j];
			show(__builtin_powil(x, e));
		}
		printf("\n");
	}

	char p[] = "abcdef", q[] = "abcxef";
	volatile unsigned long len = 6;
	int k = 0;
	printf("%d %d %d %d\n", !__builtin_memcmp_eq(p, q, 3), !__builtin_memcmp_eq(p, q, len), __builtin_memcmp_eq(p, q, 0), !__builtin_memcmp_eq(p + k++, p, len));
	printf("%d %d %d\n", k, __has_builtin(__builtin_memcmp_eq), _Generic(__builtin_memcmp_eq(p, q, 1), int: 1, default: 0));
	return 0;
}
