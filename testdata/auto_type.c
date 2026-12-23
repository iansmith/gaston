int printf(const char *, ...);

struct pair { int a; long b; };
typedef unsigned char byte;

/* The arithmetic types by number; a pointer by the size of what it points to. */
#define TYPE_ID(x) _Generic((x), char: 1, signed char: 2, unsigned char: 3, short: 4, unsigned short: 5, \
	int: 6, unsigned: 7, long: 8, unsigned long: 9, float: 12, double: 13, long double: 14, \
	struct pair: 19, _Bool: 24, __int128: 25, default: 0)
#define POINTEE(p) ((int)sizeof *(p))

#define max(a, b) ({ __auto_type _a = (a); __auto_type _b = (b); _a > _b ? _a : _b; })

static int twice(int x) { return 2 * x; }
static int calls;
static int next(void) { return ++calls; }

__auto_type file_int = 42;
static __auto_type file_dbl = 1.5;
const __auto_type file_str = "file";
__auto_type file_fn = twice;
static int table[3] = {7, 8, 9};
__auto_type file_ptr = table;
__auto_type file_size = sizeof table;

int main(void) {
	char c = 'x';
	short s = -3;
	byte b = 200;
	const int ci = 11;
	volatile long vl = 12;
	int arr[3] = {1, 2, 3};
	struct pair pr = {5, 6};
	_Bool flag = 1;

	__auto_type a_c = c;
	__auto_type a_s = s;
	__auto_type a_b = b;
	__auto_type a_sum = c + s;
	__auto_type a_ci = ci;
	__auto_type a_vl = vl;
	__auto_type a_arr = arr;
	__auto_type a_parr = &arr;
	__auto_type a_str = "lit";
	__auto_type a_pr = pr;
	__auto_type a_ppr = &pr;
	__auto_type a_fn = twice;
	__auto_type a_pfn = &twice;
	__auto_type a_f = 1.0f;
	__auto_type a_ld = 1.0L;
	__auto_type a_u = 1u;
	__auto_type a_ll = 1ll;
	__auto_type a_ul = sizeof(int);
	__auto_type a_cmp = s < c;
	__auto_type a_flag = flag;
	__auto_type a_cond = flag ? 1 : 2.0;
	__auto_type a_void = (void *)0;
	__auto_type a_pci = &ci;
	__auto_type a_i128 = (__int128)1;
	__auto_type a_chr = 'a';
	const __auto_type k = 9;
	static __auto_type st = 77;
	register __auto_type rg = 5L;

	printf("%d %d %d %d %d %d %d %d\n", TYPE_ID(a_c), TYPE_ID(a_s), TYPE_ID(a_b), TYPE_ID(a_sum),
		TYPE_ID(a_ci), TYPE_ID(a_vl), POINTEE(a_arr), POINTEE(a_parr));
	printf("%d %d %d %d %d %d %d %d\n", POINTEE(a_str), TYPE_ID(a_pr), POINTEE(a_ppr), (int)sizeof a_fn,
		(int)sizeof a_pfn, TYPE_ID(a_f), TYPE_ID(a_ld), TYPE_ID(a_u));
	printf("%d %d %d %d %d %d %d %d %d\n", (int)sizeof a_ll, TYPE_ID(a_ul), TYPE_ID(a_cmp), TYPE_ID(a_flag),
		TYPE_ID(a_cond), (int)sizeof a_void, POINTEE(a_pci), TYPE_ID(a_i128), TYPE_ID(a_chr));
	printf("%d %d %d %d %d\n", TYPE_ID(file_int), TYPE_ID(file_dbl), POINTEE(file_str), (int)sizeof file_fn,
		POINTEE(file_ptr));
	a_pci = &a_ci;          /* still a pointer to const int */
	a_void = a_ppr;
	printf("%d %d %d %d %d\n", (int)sizeof a_c, (int)sizeof a_arr, (int)sizeof *a_parr, (int)sizeof a_pr,
		(int)sizeof a_ld);

	/* values */
	a_ci = 12;              /* the qualifier of the initializer is not kept */
	a_vl++;
	a_arr[1] = 20;
	a_pr.a = 50;
	printf("%d %d %d %d %d %ld %d %d\n", a_c, a_s, a_b, a_sum, a_ci, a_vl, arr[1], pr.a);
	printf("%s %d %d %d %g %d %s\n", a_str, a_ppr->a, a_fn(4), a_pfn(5), a_cond, (*a_parr)[2], file_str);
	printf("%d %g %d %d %d %d %d %ld\n", file_int, file_dbl, file_fn(21), file_ptr[2], (int)file_size, k, st, rg);

	/* the initializer is evaluated once, and before the name is in scope */
	__auto_type n1 = next();
	printf("%d %d\n", n1, calls);
	printf("%d %d %g\n", max(3, 4), max(next(), 1), max(2, 2.5));
	printf("%d ", calls);
	printf("%d %d\n", max(max(1, 7), max(next(), 2)), calls);
	{
		int x = 5;
		long shadow = 100;
		{
			__auto_type x = x + 1;
			__auto_type shadow = (char)shadow;
			printf("%d %d %d\n", x, (int)shadow, (int)sizeof shadow);
		}
	}
	for (__auto_type i = 0u; i < 3; i++)
		printf("%d", TYPE_ID(i) + (int)i);
	for (__auto_type p = arr; p < arr + 3; p++)
		printf(" %d", *p);
	printf("\n");
	return 0;
}
