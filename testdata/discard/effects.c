/* Expressions whose value nothing uses: what they do is done, once and in
 * order, though nothing of the objects that they only name is read. The
 * objects and functions called nosuch have no definition anywhere. */
#include <stdio.h>
#include <setjmp.h>

extern int nosuch, nosuchv[4], *nosuchp;
extern int nosuchf(void);
extern struct ns { int a; int b[3]; } nosuchs;

struct s { int a; int b[3]; };
static struct s st = { 1, { 2, 3, 4 } };
static int v[4] = { 10, 11, 12, 13 };
static volatile int vol = 5;
static volatile _Complex double vc = 1.0;
static volatile union { int i; short h[2]; } vu;

static int f(const char *s) { printf("%s ", s); return 1; }
static int z(const char *s) { printf("%s ", s); return 0; }
static struct s sf(const char *s) { printf("%s ", s); return st; }
static double d(const char *s) { printf("%s ", s); return 2.5; }
static int *pf(const char *s) { printf("%s ", s); return v; }
static void vf(const char *s) { printf("%s ", s); }

static void names(void)
{
	&nosuch;
	(void)&nosuch;
	nosuch;
	nosuch + 1;
	nosuchv[2];
	&nosuchv[1] - nosuchv;
	*nosuchp;
	nosuchp[3];
	nosuchf;
	*nosuchf;
	nosuchs.b[1];
	(&nosuchs)->a;
	(long)nosuchf;
	(nosuch, nosuchv[1]), nosuchs;
	(double)nosuch * 2;
	__builtin_popcount(nosuch);
	({ nosuch; });
	for (nosuch; 0; &nosuch)
		;
	int i = (nosuchv[1], 3);
	i ? nosuch : nosuchv[0];
	printf("%d\n", i);
}

static int ret(int n)
{
	return (nosuchs.a, f("r1"), n);
}

static void retv(void)
{
	return (void)(f("rv") + nosuch);
}

static void cleaned(int *p) { printf("clean%d ", *p); }

int main(void)
{
	int i = 0, n = 3, *p = v, w[n];
	long double ld = 1;
	jmp_buf jb;

	names();
	f("a") + f("b") * f("c");
	-f("d"), !f("e"), ~f("f"), (char)f("g"), (void)(long)f("h");
	puts("");
	v[f("a")]; pf("b")[f("c")]; &pf("d")[f("e")]; *pf("f"); &*pf("g"); f("h")[v];
	puts("");
	sf("a").a; sf("b").b[f("c")]; (sf("d"), st).a; (f("e") ? sf("f") : st).b[1]; ((struct s *)pf("g"))->b[f("h")];
	puts("");
	f("a") && f("b"); z("c") && f("d"); f("e") || f("f"); z("g") || f("h"); 1 && f("i"); 0 && f("j"); 0 || f("k"); 1 || f("l");
	puts("");
	f("a") ? f("b") : f("c"); z("d") ? vf("e") : vf("f"); f("g") ?: f("h"); z("i") ?: f("j"); 1 ? f("k") : f("l"); 0 ? f("m") : f("n");
	(f("o") && 0) ? f("p") : f("q");
	puts("");
	d("a") + 1; (int)d("b"); d("c") == d("d"); d("e") ? 1.0 : d("f"); ld + d("g"); d("h") * 1.0i;
	puts("");
	__builtin_popcount(f("a")); __builtin_expect(f("b"), 1); __builtin_abs(f("c")); __builtin_isnan(d("d")); __builtin_bswap32(f("e"));
	puts("");
	({ f("a"); int q = f("b"); q + f("c"); }); ({ __attribute__((cleanup(cleaned))) int q = 7; f("d"); q; }) + f("e"); ({ if (i) f("f"); else f("g"); });
	puts("");
	i++; i++, i; (i += 2) + 1; v[i++]; &v[i = i + 1]; (i++, v)[2]; *p++; (void)*p++; -(++i); p[i--];
	printf("%d %d\n", i, (int)(p - v));
	(int[]){ f("a"), f("b") }; (struct s){ f("c"), { f("d") } }; &(struct s){ f("e") }; (struct s){ .a = f("f") }.a;
	puts("");
	(struct s){ i++ }.b[i++]; w; w[i++]; sizeof(int[i++]); (int (*)[i++])p;
	printf("%d\n", i);
	vol; (void)vol; vol + 1; vc; vu; vu.h[1]; &vol; (i = vol) + 1; vol++; vol = vol + 1;
	printf("%d %d\n", i, vol);
	for (f("a"), nosuch; i-- > 4; f("b"), nosuchv[0])
		f("c");
	switch ((f("d"), 2)) { case 2: f("e"); break; case 1: nosuchf(); }
	if ((f("f"), 0)) nosuchf();
	if (f("g") * 0) nosuchf();
	puts("");
	printf("%d ", ret(4)); retv(); (void)(f("x") ? (void)0 : retv());
	puts("");
	setjmp(jb) + 1;
	if (i++ < 8) { ({ longjmp(jb, 1); 0; }) + 1; }
	printf("%d\n", i);
	goto in;
	if (0) { in: f("in"); }
	({ if (i++ < 12) goto in; i; }), nosuch;
	printf("%d\n", i);
	return 0;
}
