/* typeof needs a type an object can have: a bit-field itself has none (an
   error, see TestGNUExtensionErrors), an expression that promotes its value
   has one. */
int printf(const char *, ...);
struct s { int a; unsigned bf : 3; signed sb : 5; long long wide : 40; unsigned long long uw : 36; } sv = { 1, 5, -3, -7, 9 };
#define NEG(x) ((__typeof__(x))-1 < 0)
int main(void) {
	struct s *sp = &sv;
	__typeof__(+sv.bf) a = -1;
	__typeof__(sv.a ? sv.bf : sv.bf) d = -1;
	__typeof__(sv.bf + 0) f = -1;
	__typeof__(sp->sb + 0) g = -1;
	__typeof__(+sv.wide) h = -1;
	__typeof__(+sv.uw) i = -1;
	__typeof__(sv.uw + 0) j = -1;
	__typeof__(-sp->sb) k = -1;
	__typeof__(sv.a) l = -1;
	printf("%d %d %d %d %d %d %d %d %d\n", (int)sizeof a, (int)sizeof d, (int)sizeof f,
		(int)sizeof g, (int)sizeof h, (int)sizeof i, (int)sizeof j, (int)sizeof k, (int)sizeof l);
	printf("%d %d %d %d %d %d %d %d %d\n", a < 0, d < 0, f < 0, g < 0, h < 0, i < 0, j < 0, k < 0, l < 0);
	printf("%d %d %d %d\n", NEG(+sv.bf), NEG(sv.sb + 0), NEG(sv.uw + 0), sv.bf);
	return 0;
}
