int printf(const char *, ...);
int g; const int cg = 4; static const int scg = 5; enum { EC = 3 }; int f(int); struct s { int a; } gs;
static int tab[] = { __builtin_constant_p(1), __builtin_constant_p(g), __builtin_constant_p(&g), __builtin_constant_p("abc"), __builtin_constant_p(&"abc"[1]),
	__builtin_constant_p(&(struct s){1}), __builtin_constant_p((int[]){1, 2}) };
int main(void) {
	int x = 1; const int cx = 2; static int sx; char buf[4];
	printf("%d %d %d %d %d %d\n", __builtin_constant_p(5), __builtin_constant_p(x), __builtin_constant_p("abc"), __builtin_constant_p(1.5), __builtin_constant_p(sizeof x), __builtin_constant_p(EC));
	printf("%d %d %d %d %d %d\n", __builtin_constant_p(cx), __builtin_constant_p(cg), __builtin_constant_p(scg), __builtin_constant_p(&g), __builtin_constant_p(&x), __builtin_constant_p((void *)0));
	printf("%d %d %d %d %d\n", __builtin_constant_p(x ? 1 : 2), __builtin_constant_p(1 ? 2 : x), __builtin_constant_p(f), __builtin_constant_p(f(1)), __builtin_constant_p(main));
	printf("%d %d %d %d %d %d\n", __builtin_constant_p(x++), __builtin_constant_p((char)300), __builtin_constant_p(-1 < 0u), __builtin_constant_p(buf), __builtin_constant_p(&sx), __builtin_constant_p("abc"[1]));
	printf("%d %d %d %d %d\n", __builtin_constant_p(&"abc"[1]), __builtin_constant_p((long)&g), __builtin_constant_p(__builtin_constant_p(x)), __builtin_constant_p(gs), __builtin_constant_p("abc" + 1));
	printf("%d %d %d %d %d\n", __builtin_constant_p(&"abc"[0]), __builtin_constant_p("abc" + 0), __builtin_constant_p((const char *)"abc"), __builtin_constant_p(L"abc"), __builtin_constant_p(&"abc"));
	printf("%d %d %d %d %d %d %d\n", tab[0], tab[1], tab[2], tab[3], tab[4], tab[5], tab[6]);
	printf("%d %d %d\n", (int)sizeof(__builtin_constant_p(x)), __builtin_constant_p(1) ? 10 : f(2), x);
	return 0;
}
int f(int a) { return a; }
