/* Initializers that override a part of what a range designator initialized,
   and the other way round. Two things are gcc's own: a part of an element to
   which a range gave a braced value that is not constant starts from zero
   again when something else initializes a part of it (a, b, c, e, k, m, o);
   a union keeps the member that was initialized last, range or not (q to u).
   A range of characters replaces just those of a string, and the string
   that is left stays in its place before them (sa to sd, ca to cg). */
int printf(const char *, ...);
struct in { int z, w; };
struct p { int x, y; struct in in; int arr[2]; };
struct xy { int x, y; };
struct q { char c; int v[3]; struct xy p; unsigned b1 : 3, b2 : 5; };
union u { int i; struct xy p; long l; };
int n1 = 101, n2 = 102, n3 = 103;
#define P(a, i) printf("%d,%d,%d,%d,%d,%d ", a[i].x, a[i].y, a[i].in.z, a[i].in.w, a[i].arr[0], a[i].arr[1])
#define XY(a, n) do { for (int i_ = 0; i_ < n; i_++) printf("%d,%d ", a[i_].x, a[i_].y); printf("\n"); } while (0)
#define U(a, n) do { for (int i_ = 0; i_ < n; i_++) printf("%d,%d ", a[i_].p.x, a[i_].p.y); printf("\n"); } while (0)
#define Q(a, n) do { for (int i_ = 0; i_ < n; i_++) printf("%d,%d,%d,%d,%d,%d,%d,%d ", a[i_].c, a[i_].v[0], a[i_].v[1], a[i_].v[2], a[i_].p.x, a[i_].p.y, a[i_].b1, a[i_].b2); printf("\n"); } while (0)
static union u su[6] = { [1 ... 1] = { .i = 1 }, [0 ... 2] = { .i = 2 }, [1 ... 5] = { .p = { .y = 3, .x = 4 } }, [4].p.y = 5, [2 ... 2] = { .p = { 6, 7 } } };
static union u sv[6] = { [5 ... 5] = { .p = { 1, 2 } }, [4 ... 4] = { .i = 3 }, [4 ... 5] = { .i = 4 }, [4 ... 4].p.x = 5, [4 ... 4] = { .i = 6 }, [5].p.y = 7, [2 ... 2] = { .i = 8 } };
static struct xy sx[8] = { [1 ... 7] = { .y = 1, .x = 2 }, [6].y = 3, [3].y = 4, [2 ... 2] = 5, [6].y = 6, [4] = { 7, 8 } };
#define D(a) do { for (int i_ = 0; i_ < 3; i_++) for (int j_ = 0; j_ < 4; j_++) printf("%d ", a[i_][j_]); printf("\n"); } while (0)
static char sa[3][4] = { [1 ... 2] = { "xyz" }, [2][0 ... 1] = 'E', [0] = "abc", [0][1 ... 2] = 'F', [0][2] = 'G' };
static char sb[3][4] = { [0 ... 2] = "xyz", [0 ... 1][1 ... 2] = 'E', [1][2] = 'H', [2] = { [0 ... 2] = 'I' }, [2] = "q" };
#define D4(a) do { for (int i_ = 0; i_ < 4; i_++) for (int j_ = 0; j_ < 4; j_++) printf("%d ", a[i_][j_]); printf("\n"); } while (0)
static char sc[4][4] = { [0 ... 3] = { "xyz" }, [0 ... 3][1] = 'E', [1] = "q" };
static char sd[4][4] = { [0 ... 3] = "xyz", [0 ... 2][1 ... 2] = 'E', [1] = "q", [3][0] = 'F', [2] = { 'G' } };
int main(void) {
	int n = 7, c = 0;
	struct p a[3] = { [0 ... 2] = { n, n, { n, n }, { n, n } }, [1].in.z = -1 };
	struct p b[3] = { [0 ... 2] = { n, n, { n, n }, { n, n } }, [1].arr[1] = -1, [1].y = -2 };
	struct p cc[3] = { [0 ... 2] = { 1, 2, { 3, 4 }, { 5, n } }, [1].y = -1 };
	struct p d[3] = { [0 ... 2] = { 1, 2, { 3, 4 }, { 5, 6 } }, [1].y = -1, [2] = { n }, [0].in = { n } };
	struct p e[3] = { [0 ... 2] = { n, n, { n, n }, { n, n } }, [1] = { .y = -1 }, [2].x = 1, [2].y = 2 };
	struct in f[3] = { [0 ... 2].z = n, [1].w = 5 };
	struct in g[3] = { [0 ... 2] = n, [1].w = 5 };
	P(a, 0); P(a, 1); printf("| "); P(b, 1); printf("| "); P(cc, 1); printf("| "); P(d, 0); P(d, 1); P(d, 2); printf("| "); P(e, 1); P(e, 2);
	printf("| %d,%d %d,%d\n", f[1].z, f[1].w, g[1].z, g[1].w);

	struct xy h[3] = { [0 ... 2] = { ++c, ++c }, [1].y = -1 };
	struct xy i[3] = { [1] = { ++c, ++c }, [1].y = -1 };
	struct xy j[3] = { [0 ... 2] = { 5, 6 }, [1].y = -1 };
	struct xy k[8] = { [1 ... 7] = { .y = 1, .x = n2 }, [6].y = n3, [3].y = n3, [2 ... 2] = 5, [6].y = 6, [4] = { 7, 8 } };
	struct xy m[8] = { [3 ... 6] = n3, [3 ... 7] = { n1 + 2, n1 + 3 }, [0 ... 3] = { 4 }, [0].x = 5, [3 ... 4] = { n2, n1 + 7 }, [2 ... 4] = 8 };
	struct xy o[8] = { [7 ... 7] = n2, [0 ... 2] = { n1, 3 }, [0 ... 2] = { n1 + 4, 5 }, [1 ... 2] = n1 };
	XY(h, 3); XY(i, 3); XY(j, 3); printf("c %d\n", c); XY(k, 8); XY(m, 8); XY(o, 8); XY(sx, 8);

	union u q[6] = { [1 ... 5] = { .i = n3 }, [5 ... 5] = { .p = { 2, 3 } }, [1 ... 2].l = 4, [4 ... 5].p.x = 5, [1 ... 1].l = n1 };
	union u r[6] = { [0 ... 2].p.x = n1, [1 ... 3] = { .i = 2 }, [2].p.y = n1 + 3, [5 ... 5] = { .p = { n1, 5 } }, [3 ... 5] = { .i = n3 }, [3].p.y = n1, [4 ... 4].l = 8 };
	union u s[4] = { [0 ... 3] = { .p = { 1, 2 } }, [1].i = 9, [2].p.y = 8, [3] = { .l = 7 }, [0].p.x = 6 };
	U(q, 6); U(r, 6); U(s, 4); U(su, 6); U(sv, 6);

	struct q t[6] = { [0] = { .c = 1, .p.x = 2, .b1 = 6 }, [5] = { .c = 3, .p = { .y = n3 } }, [1].b1 = 7, [3 ... 5] = { .b2 = 17, .p.y = 6, .b1 = 7, .c = 5 },
		[4].v[2] = 7, [3 ... 3] = { .b2 = 13, .p = { n3, 12 }, .b1 = 2, .v = { 8, 9, 10 } }, [5 ... 5] = { .c = 13, .b1 = 1, .p = { .y = 14, .x = n1 + 15 }, .b2 = 2 } };
	struct q v[6] = { [4 ... 5] = { .v = { 2, 3, 4 }, .p.y = n3, .c = 1 }, [0 ... 2] = { .p = { 7 }, .b2 = 18, .v = { [0 ... 2] = 6 } }, [3] = { .c = 8, .v = { [2 ... 2] = 9 }, .b2 = 19 },
		[5] = { .b1 = 3 }, [1].v[1] = 10, [0 ... 1].b2 = 4 };
	Q(t, 6); Q(v, 6);

	int ch = 'N';
	char ca[3][4] = { [1 ... 2] = { "xyz" }, [2][0 ... 1] = 'E', [0] = "abc", [0][1 ... 2] = 'F', [0][2] = 'G' };
	char cb[3][4] = { [0 ... 2] = "xyz", [0 ... 1][1 ... 2] = ch, [1][2] = 'H', [2] = { [0 ... 2] = 'I' }, [2] = "q" };
	char cd[3][4] = { [0][0 ... 3] = 'c', [0] = "a", [1][1 ... 2] = ch, [1] = { "b" }, [2] = "xyz", [2][1 ... 1] = ch, [2][0 ... 2] = 'd', [2][3] = ch };
	_Complex double z[4] = { 1, 2, [0 ... 2] = 3, [1] = 4, [1 ... 1] = 5 };
	D(sa); D(sb); D(ca); D(cb); D(cd);
	char ce[4][4] = { [0 ... 3] = { "xyz" }, [0 ... 3][1] = ch, [1] = "q" };
	char cf[4][4] = { [0 ... 3] = "xyz", [0 ... 2][1 ... 2] = ch, [1] = "q", [3][0] = 'F', [2] = { 'G' } };
	char cg[4][4] = { [0 ... 3] = "xyz", [1 ... 3][0] = ch, [2][2] = 'H', [1 ... 2] = { [3] = 'K' }, [0 ... 3][1] = 'I', [2] = "ab", [1][1] = 'J' };
	D4(sc); D4(sd); D4(ce); D4(cf); D4(cg);
	printf("%g %g %g %g\n", __real__ z[0], __real__ z[1], __real__ z[2], __real__ z[3]);
	return 0;
}
