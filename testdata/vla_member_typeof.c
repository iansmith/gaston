// The operand of a typeof that is the type of a member is not evaluated, as in
// gcc 13; the bounds of a type name in a typeof are.
int printf(const char *, ...);
static int buf[64];

int main(void) {
	int n = 2;
	int (*q)[n] = (void *)buf;
#define SHOW printf("%d %d\n", n, (int)((int *)q - buf))
	{ struct { typeof(q++) a, b; } s; printf("%d ", (int)sizeof *s.a); SHOW; }
	{ struct { typeof(q++) (*a)[n++], b; } s; printf("%d ", (int)sizeof *s.a); SHOW; }
	{ union { typeof(typeof(q++)) a; } u; SHOW; }
	(void)sizeof(struct { typeof(q++) *a; });
	SHOW;
	{ struct { typeof(int[n++]) *m, *k; } s; printf("%d %d ", (int)sizeof *s.m, (int)sizeof *s.k); SHOW; }
	{ struct { typeof((int (*)[n++])buf) m; } s; printf("%d ", (int)sizeof *s.m); SHOW; }
	{ typeof(q++) r; printf("%d ", (int)sizeof *r); SHOW; }
}
