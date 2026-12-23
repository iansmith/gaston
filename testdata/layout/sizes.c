/* sizeof, _Alignof and member offsets. */
#include <stddef.h>
int printf(const char *, ...);
#define SZ(T) printf("%s: %d %d\n", #T, (int)sizeof(T), (int)_Alignof(T))
#define OFF(T, m) printf("%s.%s: %d\n", #T, #m, (int)offsetof(T, m))
#define EX(e) printf("%s = %d\n", #e, (int)(e))

typedef int row_t[3];
typedef row_t grid_t[2];
typedef char tag_t[5];
typedef struct { char c; row_t r; } withrow;
enum color { RED, GREEN };
struct empty_tail { long a; char b; };
struct mixed { char a; short b; char c; int d; char e; long f; char g; };
struct f2 { float x, y; };
struct nest4 { struct f2 p; float q; };
struct nest8 { char c; struct empty_tail t; char d; };
struct arrs { char a[3]; short b[3]; int c[2]; double d; char e[1]; };
struct __attribute__((packed)) pk { char a; int b; short c; long d; };
struct pkin { char a; struct pk p; int b; };
struct ptrs { char c; char *p; char d; int (*f)(int); void *v[3]; };
struct flex { int n; short tail[]; };
struct bools { _Bool a, b; signed char c; int d; _Bool e; };
struct i128 { char c; __int128 v; };
struct anon { char c; struct { short s; int i; }; union { char u; long l; }; char z; };
struct over { char c; _Alignas(16) char d; char e; };
struct __attribute__((aligned(16))) al { int a; };
struct __attribute__((__aligned__(8))) al8 { char a; };
struct __attribute__((aligned)) almax { char a; };
union un { char c[5]; int i; };
union un2 { struct mixed m; short s; char c[41]; };
struct grid { char c; grid_t g; tag_t t; short last; };

int main(void)
{
	struct mixed arr[3];
	struct mixed *pm = arr;
	grid_t g;
	char s[] = "hello";
	int inferred[] = {1, 2, 3, [6] = 1};
	struct f2 fs[] = {{1, 2}, {3, 4}, {5, 6}};
	long dbl[4][5];
	char *names[7];

	SZ(char); SZ(signed char); SZ(unsigned char); SZ(_Bool);
	SZ(short); SZ(unsigned short); SZ(int); SZ(unsigned); SZ(long); SZ(unsigned long); SZ(long long);
	SZ(float); SZ(double); SZ(long double); SZ(__int128);
	SZ(char *); SZ(void *); SZ(struct mixed *); SZ(int (*)(int)); SZ(enum color);
	SZ(int[7]); SZ(char[7]); SZ(char *[7]); SZ(short[3][5]); SZ(row_t); SZ(grid_t); SZ(tag_t); SZ(withrow);
	SZ(size_t); SZ(wchar_t);
	SZ(struct empty_tail); SZ(struct mixed); SZ(struct f2); SZ(struct nest4); SZ(struct nest8);
	SZ(struct arrs); SZ(struct pk); SZ(struct pkin); SZ(struct ptrs); SZ(struct flex); SZ(struct bools);
	SZ(struct i128); SZ(struct anon); SZ(struct over); SZ(struct al); SZ(struct al8); SZ(struct almax); SZ(union un); SZ(union un2);
	SZ(struct grid); SZ(struct mixed[3]); SZ(struct al[3]);

	OFF(struct mixed, b); OFF(struct mixed, c); OFF(struct mixed, d); OFF(struct mixed, e);
	OFF(struct mixed, f); OFF(struct mixed, g);
	OFF(struct nest4, q); OFF(struct nest8, t); OFF(struct nest8, d);
	OFF(struct arrs, b); OFF(struct arrs, c); OFF(struct arrs, d); OFF(struct arrs, e);
	OFF(struct pk, b); OFF(struct pk, c); OFF(struct pk, d); OFF(struct pkin, p); OFF(struct pkin, b);
	OFF(struct ptrs, p); OFF(struct ptrs, d); OFF(struct ptrs, f); OFF(struct ptrs, v);
	OFF(struct flex, tail); OFF(struct bools, b); OFF(struct bools, c); OFF(struct bools, d); OFF(struct bools, e);
	OFF(struct i128, v); OFF(struct anon, s); OFF(struct anon, i); OFF(struct anon, l); OFF(struct anon, z);
	OFF(struct over, d); OFF(struct over, e); OFF(struct grid, g); OFF(struct grid, t); OFF(struct grid, last);
	OFF(withrow, r);

	EX(sizeof arr); EX(sizeof arr[0]); EX(sizeof *pm); EX(sizeof pm); EX(sizeof pm->d); EX(sizeof arr->e);
	EX(sizeof g); EX(sizeof g[0]); EX(sizeof g[0][0]); EX(sizeof s); EX(sizeof "abc"); EX(sizeof L"abc");
	EX(sizeof inferred); EX(sizeof inferred / sizeof inferred[0]); EX(sizeof fs); EX(sizeof dbl); EX(sizeof dbl[1]);
	EX(sizeof names); EX(sizeof *names); EX(sizeof **names); EX(sizeof(s[0])); EX(sizeof &s[0]);
	EX(sizeof 1); EX(sizeof 1.0); EX(sizeof 'a'); EX(sizeof((char)1)); EX(sizeof((long)1));
	EX(sizeof((struct pk *)0)->d); EX(sizeof((struct grid *)0)->g[1]);
	return 0;
}
