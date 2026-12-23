/* The bytes of initialized objects with static and automatic storage. */
int printf(const char *, ...);
typedef unsigned char u8;
typedef int row_t[3];
struct f2 { float x, y; };
struct nest4 { struct f2 p; float q; };
struct mix { char a; short b; int c; signed char d; long e; float f; _Bool g; u8 h[3]; };
struct arr { char s[5]; struct { short v; char c; } in[2]; row_t r; };
struct bf { unsigned a : 3; int b : 5; unsigned c : 12; long d : 40; _Bool e : 1; char f; };
union un { int i; char c[8]; };
struct __attribute__((packed)) pk { char a; int b; short c; double d; };
#define LIST(P) \
	P short sh[4] = {1, -2, 3}; \
	P u8 u[] = {1, 2, 255, 300 & 255}; \
	P signed char sc[3] = {-1, 2, -128}; \
	P _Bool bo[4] = {0, 7, 1}; \
	P float fl[] = {1.5, 2, -0.1}; \
	P double db[2] = {0.1}; \
	P long lg[2] = {-1, 1L << 40}; \
	P char s1[] = "hey", s2[6] = "ab", s3[2] = "xy"; \
	P unsigned wide[] = L"hé"; \
	P int grid[2][3] = {{1, 2}, {4, 5, 6}}; \
	P char names[3][4] = {"ab", "cde"}; \
	P struct mix mx = {1, -2, 3, -4, 5, 6.5, 7, {8, 9}}; \
	P struct mix mxs[2] = {{.c = 9, .h[1] = 3}, {.g = 1, .a = 2}}; \
	P struct arr ar = {"abc", {{1, 'x'}, {-2, 'y'}}, {7, 8, 9}}; \
	P struct nest4 n4[2] = {{{1, 2}, 3}, {{4, 5}, 6}}; \
	P struct bf bf = {5, -3, 0xabc, -2, 1, 'z'}; \
	P union un un = {.c = "uni"}; \
	P struct pk pk[2] = {{1, 2, 3, 4}, {5, 6, 7, 8}};

/* Padding is not compared: it is unspecified for automatic objects. */
#define DUMP(x) dump(#x, (u8 *)&x, sizeof x)
static void dump(const char *name, u8 *p, int n)
{
	int i;
	printf("%s %d:", name, n);
	for (i = 0; i < n; i++) printf(" %02x", p[i]);
	printf("\n");
}
#define PLAIN DUMP(sh); DUMP(u); DUMP(sc); DUMP(bo); DUMP(fl); DUMP(db); DUMP(lg); DUMP(s1); DUMP(s2); DUMP(s3); \
	DUMP(wide); DUMP(grid); DUMP(names); DUMP(n4); DUMP(pk);
#define MIXED(m) printf("%d %d %d %d %ld %g %d %d %d %d\n", m.a, m.b, m.c, m.d, m.e, m.f, m.g, m.h[0], m.h[1], m.h[2])
#define FIELDS MIXED(mx); MIXED(mxs[0]); MIXED(mxs[1]); \
	printf("%s %d %c %d %c %d\n", ar.s, ar.in[0].v, ar.in[0].c, ar.in[1].v, ar.in[1].c, ar.r[2]); \
	printf("%d %d %x %ld %d %c %s\n", bf.a, bf.b, bf.c, (long)bf.d, bf.e, bf.f, un.c);

LIST()
short *ptrs[3] = {sh, &sh[2], sh + 3};
int *cell = &grid[1][2];
char *third = &names[2][1];
struct mix *second = mxs + 1;
u8 *member = &mxs[1].h[2];
short z1; char z2; int z3[3]; struct mix z4;

static void locals(void) { LIST() PLAIN FIELDS }
static void statics(void) { LIST(static) PLAIN FIELDS }

int main(void)
{
	PLAIN DUMP(mx); DUMP(mxs); DUMP(ar); DUMP(bf); DUMP(un);
	FIELDS
	locals();
	statics();
	printf("%d %d %d\n", (int)(ptrs[1] - ptrs[0]), (int)(ptrs[2] - sh), *ptrs[1]);
	printf("%d %d %d %d\n", *cell, (int)(third - &names[0][0]), second->a, (int)(member - (u8 *)mxs));
	printf("%d %d %d %ld\n", z1, z2, z3[2], z4.e);
	return 0;
}
