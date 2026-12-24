/* typeof(expression) as the type of a struct or union member: the layout
   needs the type where the struct is defined. */
int printf(const char *, ...);
int g; long arr[3]; const short cs = 3; double dd; int fn(int);
struct in { char c; long l; };
struct in gi;
struct a { char c; __typeof__(2.5L) v; };
struct b { char c; __typeof__(g) i; __typeof__(arr) m; __typeof__(&g) p; __typeof__(g + 1L) l; };
union u { __typeof__(1.5f) f; __typeof__((char)1) ch; };
struct c { __typeof__(arr[0]) x : 5; __typeof__(3u) y : 3; __typeof__(sizeof 0) z; };
struct d { __typeof__(g) a, *b, c[3], (*d)(void); const __typeof__(g) e; __typeof__(cs) f; __typeof__(gi) s; __typeof__(gi.l) t; __typeof__(fn) *call; __typeof__(&fn) call2; };
struct e { char c; __typeof__(dd) d __attribute__((packed)); __typeof__(g) i __attribute__((aligned(16))); };
struct f { __typeof__(__typeof__(g) *) pp; __typeof__(*(long *)0) l; __typeof__(fn(1)) r; __typeof__(g++) nochange; __typeof__((void)0, cs) comma; };
int main(void) {
	struct { __typeof__(g) q; __typeof__(1 ? 2.0 : 1) d; } loc;
	int n = 3;
	struct { char c; __typeof__(n) k; __typeof__(n * 2.0f) fl; } loc2 = { 1, 2, 1.5f };
	{
		char n = 'x'; /* hides the int */
		struct { char c; __typeof__(n) k; } loc3 = { 1, n };
		printf("%d %c\n", (int)sizeof loc3, loc3.k);
	}
	printf("%d %d %d %d %d\n", (int)sizeof(struct a), (int)sizeof(struct b), (int)sizeof(union u), (int)sizeof(struct c), (int)sizeof loc);
	printf("%d %d %d %g\n", (int)__builtin_offsetof(struct a, v), (int)__builtin_offsetof(struct b, m), loc2.k, loc2.fl);
	struct d d = { 1, &g, { 2, 3, 4 }, 0, 5, 6, { 'c', 7 }, 8, fn, fn };
	printf("%d %d %d %d %d %d %d %d %d %d %d\n", (int)sizeof d, (int)sizeof d.c, (int)sizeof d.f, (int)sizeof d.s, (int)__builtin_offsetof(struct d, t),
		d.a + d.c[2] + d.e + d.f + (int)d.s.l + (int)d.t, d.call(1), d.call2(2), (int)sizeof(struct e), (int)__builtin_offsetof(struct e, d), (int)__builtin_offsetof(struct e, i));
	struct c c = { -3, 5, 99 };
	printf("%d %d %d %d %d\n", (int)c.x, c.y, (int)c.z, (int)sizeof(struct f), g);
	printf("%d %d %d %d\n", __builtin_types_compatible_p(__typeof__(((struct d *)0)->e), const int), __builtin_types_compatible_p(__typeof__(((struct d *)0)->f), const short),
		__builtin_types_compatible_p(__typeof__(((struct f *)0)->comma), short), __builtin_types_compatible_p(__typeof__(((struct b *)0)->m), long[3]));
	return 0;
}
int fn(int x) { return x + 40; }
