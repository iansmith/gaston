/* GNU C: __alignof__ of a variable or of a member is the alignment of that
   object, with what its declaration says (_Alignas, the aligned and packed
   attributes); of any other expression it is the alignment of its type. */
int printf(const char *, ...);
#define A(n) __attribute__((aligned(n)))
int x A(16); char c A(8); _Alignas(32) char ca; double dd; int arr[4] A(64); int plain;
int lo A(1); long lo2 A(2);
struct s { char a; int b A(16); int pk __attribute__((packed)); long l; char arr[3] A(8); int m1 A(1); long m2 A(2); } sv, *sp = &sv, sarr[2];
struct p { char a; int i; long l; } __attribute__((packed)) pv;
struct q { char a; long m __attribute__((packed, aligned(2))); long n __attribute__((packed)); } qv;
typedef int ai A(32); ai tv;
struct s2 { char c; struct s in; struct { int anon A(8); }; } s2v;
union un { char c; double d A(32); } unv;
extern int ex A(128); int ex; int ex2; extern int ex2 A(64);
/* in constant expressions, where the declarations are still being read */
char buf[_Alignof(x)]; enum { E = __alignof__(sv.b) };
_Static_assert(__alignof__(x) == 16 && __alignof__(sv.b) == 16 && __alignof__(pv.l) == 1 && __alignof__(ex) == 128, "");
static int st = __alignof__(x) + __alignof__(qv.n);
struct w { char pad[__alignof__(x)]; int v; };

static int scopes(int p, double d) { int x; { static long x A(32); return __alignof__(p) * 1000 + __alignof__(x) * 10 + __alignof__(d); } }
static int hidden(void) { int x; return __alignof__(x); }

int main(void) {
	static int loc A(64); int au A(32); register int r = 0;
	int vla_n = 3; char vla[vla_n] A(16); _Alignas(8) char k;
	printf("%d %d %d %d %d %d %d %d\n", (int)_Alignof(x), (int)_Alignof(c), (int)_Alignof(ca), (int)_Alignof(dd), (int)_Alignof(arr), (int)_Alignof(plain), (int)_Alignof(lo), (int)_Alignof(lo2));
	printf("%d %d %d %d %d %d %d\n", (int)__alignof__(sv.b), (int)__alignof__(sv.pk), (int)__alignof__(sp->b), (int)__alignof__(sv.arr), (int)__alignof__(sp->l), (int)__alignof__(sv.m1), (int)__alignof__(sv.m2));
	printf("%d %d %d %d\n", (int)__alignof__(pv.i), (int)__alignof__(pv.l), (int)__alignof__(pv), (int)__alignof__(struct p));
	printf("%d %d %d %d\n", (int)__alignof__(qv.m), (int)__alignof__(qv.n), (int)sizeof qv, (int)__alignof__(qv));
	printf("%d %d %d %d %d %d\n", (int)_Alignof(tv), (int)_Alignof(loc), (int)_Alignof(au), (int)__alignof__(vla), (int)__alignof__(k), (int)__alignof__(vla[0]));
	printf("%d %d %d %d %d\n", (int)__alignof__((x)), (int)__alignof__(x + 1), (int)__alignof__(*&x), (int)__alignof__(arr[1]), (int)__alignof__(*arr));
	printf("%d %d %d %d %d %d\n", (int)__alignof__(s2v.in.b), (int)__alignof__(sarr[1].b), (int)__alignof__((&sv)->pk), (int)__alignof__((sv).b), (int)__alignof__(s2v.in), (int)__alignof__(s2v.anon));
	printf("%d %d %d %d %d\n", (int)__alignof__(ex), (int)__alignof__(ex2), (int)__alignof__(r), (int)__alignof__((0, x)), (int)__alignof__(x = 1));
	printf("%d %d %d %d %d\n", (int)__alignof__(*(long *)(char *)&x), (int)__alignof__(*(ai *)&x), (int)__alignof__(main), (int)__alignof__("str"), (int)__alignof__((struct s){0}.b));
	printf("%d %d %d %d %d %d %d\n", (int)sizeof buf, E, st, (int)sizeof(struct w), (int)__alignof__(unv.d), (int)__alignof__(unv), (int)__alignof__(__typeof__(x)));
	printf("%d %d\n", scopes(1, 2), hidden());
	return 0;
}
