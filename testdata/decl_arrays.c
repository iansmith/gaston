// Declarators whose meaning depends on true array types: flexible arrays of
// structs, pointers to arrays, array typedefs and arrays of arrays.
int printf(const char *, ...);
void *malloc(unsigned long);
void *memcpy(void *, const void *, unsigned long);

struct seg { unsigned long addr, vaddr, size; };
struct loadmap { unsigned short version, nsegs; struct seg segs[]; };

union addr { struct { unsigned char b[4]; } v4; long align; };
struct iface { struct iface *next; union addr addr, mask, ifu; };
struct mixed { int a, b[3], *c; short s : 3, : 2, t : 5; char d; long double x, y[2]; };

typedef struct jb { long r[3]; int flag; } jb[1];
typedef struct { char c; } three[3];
typedef int row[4];
typedef row grid[2], *rowp;
typedef unsigned int key4[4], sbox[2][3];
struct ctx { sbox s; key4 p; };

static const struct ctx init = {{{1, 2, 3}, {4, 5, 6}}, {7, 8, 9, 10}};
static const char states[]['z' - 'A' + 1] = {{['a' - 'A'] = 1, ['z' - 'A'] = 2}, {['A' - 'A'] = 3}};

static int sum(int (*a)[4], int n) {
	int s = 0;
	for (int i = 0; i < n; i++) for (int j = 0; j < 4; j++) s = s * 3 + a[i][j];
	return s;
}
static int sum2(int a[][4], row b) { return a[1][2] + b[3]; }
static int set(jb j, int v) { j->flag = v; j[0].r[2] = v + 1; return sizeof j; }
static char (*fill(char (*buf)[10], int c))[10] {
	for (int i = 0; i < 9; i++) (*buf)[i] = c + i;
	(*buf)[9] = 0;
	return buf + 1;
}
static int times(const struct seg t[2]) { return t[0].size * 10 + t[1].addr; }

int main(void) {
	struct loadmap *m = malloc(sizeof *m + 3 * sizeof(struct seg));
	m->nsegs = 3;
	for (int i = 0; i < 3; i++) m->segs[i].addr = i, m->segs[i].size = 10 * i;
	printf("%d %lu %lu %d %d\n", (int)sizeof *m, m->segs[2].size, m->segs->addr,
		(int)((char *)&m->segs[2] - (char *)m), (int)sizeof m->segs[0]);

	struct iface f;
	f.addr.v4.b[1] = 7; f.mask.align = -1; f.ifu.v4.b[3] = 9; f.next = &f;
	printf("%d %d %d\n", f.addr.v4.b[1], f.next->mask.v4.b[3], f.ifu.v4.b[3]);
	struct mixed x = {1, {2, 3, 4}, x.b + 1, -2, 9, 'd'};
	printf("%d %d %d %d %d %d %d\n", x.b[0], x.b[2], *x.c, x.s, x.t, (int)((char *)&x.d - (char *)&x), (int)((char *)&x.y - (char *)&x));

	jb j;
	three t3;
	printf("%d %d %d %d\n", set(j, 5), j->flag, (int)j[0].r[2], (int)sizeof j);
	printf("%d %d %d %d %d\n", (int)sizeof t3, (int)sizeof(grid), (int)sizeof(rowp), (int)sizeof(struct ctx), (int)sizeof(key4));

	grid g = {{1, 2, 3, 4}, {5, 6, 7, 8}};
	rowp r = g;
	printf("%d %d %d %d\n", sum(g, 2), sum2(g, g[0]), r[1][3], (*(r + 1))[0]);
	printf("%u %u %u\n", init.s[1][0], init.s[0][2], init.p[3]);
	printf("%d %d %d %d %d\n", (int)sizeof states, (int)sizeof states[0], states[0]['a' - 'A'], states[0]['z' - 'A'], states[1][0]);

	char bufs[2][10], (*p)[10] = bufs;
	char (*q)[10] = fill(p, 'a');
	fill(q, 'A');
	printf("%s %s %d %d\n", bufs[0], p[1], (int)((char *)q - (char *)p), (int)sizeof *p);

	char *a[2][2] = {{"00", "01"}, {"10", "11"}}, **w = a[1] + 1, *(*ap)[2] = a;
	printf("%s %s %s %d\n", a[1][0], *w, ap[1][0], (int)sizeof a);
	short cube[2][3][4], (*cp)[3][4] = cube;
	cube[1][2][3] = 42;
	printf("%d %d %d %d\n", (int)sizeof cube, (int)sizeof cube[0], cp[1][2][3], (int)((char *)&cube[1][0][1] - (char *)cube));

	struct seg s2[2] = {{1, 2, 3}, {4, 5, 6}};
	printf("%d\n", times(s2));
	char s1[3], s4[sizeof s1 * 2], s5[sizeof "str" + 2];
	int s6[2], s7[sizeof s6 / sizeof *s6 + 1];
	printf("%d %d %d %d\n", (int)sizeof s1, (int)sizeof s4, (int)sizeof s5, (int)sizeof s7);
	int fns = sizeof(int (*(*)[3])(void)), five[sizeof(struct { char c; int i[2]; })];
	printf("%d %d %d\n", fns, (int)sizeof five, (int)sizeof(union { char c[5]; short s; }));
	return 0;
}
