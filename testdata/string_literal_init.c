/* String literals in the initializers of static objects, as gcc folds them:
   two literals of the same characters are one object, two others are apart,
   and a character of a literal is a value. */
int printf(const char *, ...);

int z = (&"Foobar"[1] - &"Foobar"[0]); /* gcc.c-torture/compile/20001116-1.c */
long diff[] = {"abc" - "abc", ("abc" + 2) - "abc", &"abc"[3] - "abc", &"Foobar"[4] - &"Foobar"[1],
	(char *)L"ab" + 4 - (char *)L"ab", L"ab" + 1 - L"ab", (long)"abc" - (long)"abc", &"abc"[1] - "abc" + ("x" - "x"),
	"ab" "c" + 1 - "abc"};
int cmp[] = {"abc" == "abc", "abc" != "abc", "abc" == "abd", "abc" != "abd", "abc" + 1 == "abc", "abc" + 1 > "abc",
	"abc" < "abc" + 1, &"Foobar"[1] > &"Foobar"[0], "abc" == "abcd", "abc" == "", "abc" + 1 == "abd" + 1, "abc" == 0, !"abc",
	"abc" && 1, (long)"abc" == (long)"abd"};
char elem[] = {"abc"[1], "abc"[3], 2["abc"], ("abc")[0], (*&"abc")[1], "abc"[1] + "xy"[0], u8"abc"[2]};
int bound[(&"Foobar"[3] - &"Foobar"[0])];
enum { E = "ab" + 1 - "ab" };

int obj;
int other[] = {"abc" == (char *)&obj, (void *)"abc" != (void *)printf};

/* one object for the literals of the same characters */
const char *p = "same", *q = "same", *r = "same" + 2;
const char *const cs = "same";
long viaconst = cs - "same";
struct pair {
	const char *a, *b;
} pairs[2] = {{"k", "k"}, {"k", "j"}};

static int local(void) {
	static long d = "abc" + 1 - "abc";
	static char c = "abc"[1];
	static const char *s = "same";
	return (int)d + c + (s == p);
}

int main(void) {
	unsigned i;
	printf("%d |", z);
	for (i = 0; i < sizeof diff / sizeof diff[0]; i++)
		printf(" %ld", diff[i]);
	printf(" |");
	for (i = 0; i < sizeof cmp / sizeof cmp[0]; i++)
		printf(" %d", cmp[i]);
	printf("\n");
	for (i = 0; i < sizeof elem; i++)
		printf("%d ", elem[i]);
	printf("| %d %d | %d %d\n", (int)(sizeof bound / sizeof bound[0]), E, other[0], other[1]);
	printf("%d %d %d %ld | %d %d %d | %d\n", p == q, r == p + 2, cs == p, viaconst, pairs[0].a == pairs[0].b, pairs[1].a == pairs[0].a,
		pairs[1].a == pairs[1].b, local());
	return 0;
}
