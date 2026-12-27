// The scope of a declared name begins in front of its initializer: array
// bounds in there see the object itself and not an outer one of that name.
int printf(const char *, ...);
static long buf[64];
#define SZ(n) ((int)sizeof *((struct { int (*a)[n]; } *)buf)->a)
struct s { int a; char c[3]; };
static int L(int v) { printf("L%d ", v); return v; }
static int set(int *p) { *p = 5; return 3; }
static int size(const struct s *p) { return sizeof *p; }

int z[2] = {sizeof(int[sizeof z])};

int main(void) {
	int n = 1, a = 1;
	{ int n[2] = {sizeof(int[sizeof n])}; printf("%d\n", n[0]); }
	{ int n[2] = {SZ(L(sizeof n)), 4}; printf("%d\n", n[0]); }
	{ int a = SZ(set(&a)); printf("%d\n", a); }
	printf("%d\n", a);
	{ int a[2] = {SZ(set(a)), L(9)}, b = SZ(L(a[1])); printf("%d %d\n", a[0], b); }
	enum { v = 9 };
	{
		struct s v = {1, {SZ(size(&v))}}, w = v;
		const struct s *q = &w, *r = {(void *)(long)SZ(size(q))};
		printf("%d %d\n", w.c[0], (int)(long)r);
	}
	for (int n = SZ(sizeof n), *m = (void *)(long)SZ(sizeof m); n < 17; n++) printf("%d %d\n", n, (int)(long)m);
	{ int x[3] = {[1] = sizeof(char[sizeof x])}; printf("%d\n", x[1]); }
	{ static int n[3] = {sizeof(int[sizeof n])}; static char *p = (char *)((char(*)[sizeof p])0 + 1); printf("%d %d %d\n", z[0], n[0], (int)(long)p); }
	{ int n = ({ int k[sizeof n]; { int n[7] = {sizeof(char[sizeof n])}; k[0] = n[0]; } k[0] + (int)sizeof k; }); printf("%d\n", n); }
	{ int n = 0; n = n + SZ(sizeof n); printf("%d\n", n); }
	printf("%d\n", n);
}
