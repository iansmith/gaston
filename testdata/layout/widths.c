/* Loads and stores have the width of the object: neighbours stay intact. */
int printf(const char *, ...);
typedef unsigned char u8;
typedef unsigned short u16;

/* Each cell is written in every way; the bytes around it must stay 0xEE. */
static u8 mem[64];
static void fill(void) { int i; for (i = 0; i < 64; i++) mem[i] = 0xEE; }
static void show(const char *what, int off, int size)
{
	int i, bad = 0;
	printf("%s:", what);
	for (i = 0; i < size; i++) printf(" %02x", mem[off + i]);
	for (i = 0; i < 64; i++) if ((i < off || i >= off + size) && mem[i] != 0xEE) bad++;
	printf(" bad=%d\n", bad);
}
#define INT(T) do { \
	T *p = (T *)(mem + 16), v; struct { char g; T m; char h; } *s = (void *)(mem + 32); \
	fill(); *p = -2; show(#T " *p", 16, sizeof(T)); \
	fill(); p[0] = 0x1234567890abcdef; show(#T " p[0]", 16, sizeof(T)); \
	fill(); *p = 5; *p += 300; show(#T " +=", 16, sizeof(T)); \
	fill(); *p = 0; (*p)--; show(#T " --", 16, sizeof(T)); \
	fill(); *p = 0; --*p; ++*p; (*p)++; show(#T " ++", 16, sizeof(T)); \
	fill(); *p = 1; *p <<= 7; *p |= 3; *p ^= 1; show(#T " bits", 16, sizeof(T)); \
	fill(); s->m = -3; show(#T " member", (int)((char *)&s->m - (char *)mem), sizeof(T)); \
	fill(); *p = -2; v = *p; printf("%ld %ld %d %d\n", (long)v, (long)*p, v == *p, *p < 0); \
	v = 0; *&v = -1; printf("%ld\n", (long)v); \
	} while (0)
#define FLT(T) do { \
	T *p = (T *)(mem + 16), v; \
	fill(); *p = 1.1; show(#T " *p", 16, sizeof(T)); \
	*p += 1; show(#T " +=", 16, sizeof(T)); (*p)++; show(#T " ++", 16, sizeof(T)); \
	v = *p; printf("%d %d %d\n", v == *p, v == p[0], (int)(v * 8)); \
	} while (0)

#define COPY(n) do { \
	struct c##n { u8 b[n]; } a, *p = (struct c##n *)(mem + 9); int i; \
	for (i = 0; i < n; i++) a.b[i] = i + 1; \
	fill(); *p = a; show("copy " #n, 9, n); \
	fill(); *p = (struct c##n){{7}}; show("lit " #n, 9, n); } while (0)

struct mixed { char a; short b; int c; float f; long d; signed char e; _Bool g; };
struct inner { u8 a[3]; u16 b; };
struct outer { u8 g0; struct inner in[2]; u8 g1; };

u8 g1 = 1, g2 = 2; u16 g3 = 3; int g4 = 4; float gf = 1.5f; double gd = 2.5; signed char g5 = -5; _Bool g6 = 1;
static u8 s1, s2, s3; static u16 s4, s5;

int main(void)
{
	struct mixed m = {1, 2, 3, 4.5f, 5, -6, 7}, n;
	struct outer o;
	u8 a = 1, b = 2, c = 3;
	short sh[4] = {-1, -2};
	float fl[3] = {0.1f, 2};
	int i;
	u8 *q;

	INT(char); INT(signed char); INT(unsigned char); INT(short); INT(unsigned short);
	INT(int); INT(unsigned); INT(long); INT(unsigned long);
	FLT(float); FLT(double);
	COPY(1); COPY(2); COPY(3); COPY(4); COPY(5); COPY(6); COPY(7); COPY(8); COPY(9); COPY(11); COPY(12);
	COPY(13); COPY(15); COPY(16); COPY(17); COPY(23); COPY(24); COPY(31); COPY(33);
	fill(); *(_Bool *)(mem + 20) = 256; show("bool", 20, 1);

	n = m;
	printf("%d %d %d %g %ld %d %d\n", n.a, n.b, n.c, n.f, n.d, n.e, n.g);
	n.b = 0x12345; n.a += 255; n.e -= 125; n.g = 0.5; n.f /= 4;
	printf("%d %d %d %g %ld %d %d\n", n.a, n.b, n.c, n.f, n.d, n.e, n.g);
	q = (u8 *)&o;
	for (i = 0; i < (int)sizeof o; i++) q[i] = 0x55;
	o.in[1].b = 0xabcd; o.in[0].a[2] = 9;
	for (i = 0; i < (int)sizeof o; i++) printf("%02x", q[i]);
	printf("\n");
	o.in[0] = o.in[1];
	printf("%x %x %d %d\n", o.in[0].b, o.in[0].a[2], o.g0, o.g1);
	q = &b; *q = 77; printf("%d %d %d\n", a, b, c);
	q = &a; *q += 255; printf("%d %d %d\n", a, b, c);
	printf("%d %d %d %d %g %g %g\n", sh[0], sh[1], sh[2], sh[3], fl[0], fl[1], fl[2]);
	g1 += 255; g2--; g3 -= 4; g4 <<= 2; gf *= 1.25f; gd /= 4; g5 -= 124; g6 = 100;
	printf("%d %d %d %d %g %g %d %d\n", g1, g2, g3, g4, gf, gd, g5, g6);
	s2 = 0x1ff; s4 = 0x1ffff; printf("%d %d %d %d %d\n", s1, s2, s3, s4, s5);
	*(int *)&s4 = 0; printf("%d\n", s4);
	return 0;
}
