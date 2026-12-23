/* Pointer arithmetic: strides of every element type. */
int printf(const char *, ...);
typedef int row_t[3];
typedef short row6_t[6];
struct f2 { float x, y; };
struct nest4 { struct f2 p; float q; };
struct s3 { char a[3]; };
struct s12 { int a, b, c; };
struct s24 { long a; int b; char c; };
struct __attribute__((packed)) s7 { char a; int b; short c; };
union u6 { short s[3]; char c; };

#define D(p, q) (int)((char *)(p) - (char *)(q))
#define TRY(T) do { \
	typedef T elem; elem a[9], *p = a, *q; long n = 3; int i = 2; char c = 1; \
	printf("%s:", #T); \
	printf(" %d", D(a + 1, a)); printf(" %d", D(p + n, a)); printf(" %d", D(i + p, a)); \
	printf(" %d", D(&a[4], a)); printf(" %d", D(&p[n], a)); printf(" %d", D(&i[a], a)); printf(" %d", D(p + c, p)); \
	q = p; p++; printf(" %d", D(p, a)); ++p; printf(" %d", D(p, a)); p += 4; printf(" %d", D(p, a)); \
	p--; printf(" %d", D(p, a)); --p; printf(" %d", D(p, a)); p -= n; printf(" %d", D(p, a)); \
	p = &a[7]; printf(" %d", (int)(p - q)); printf(" %d", (int)(p - a)); printf(" %d", (int)(&a[8] - &a[2])); \
	printf(" %d", (int)(q - p)); printf(" %d", D(p - n, a)); printf(" %d", D(&p[-2], a)); \
	printf(" %d", D(&a + 1, a)); printf("\n"); } while (0)

int ga[5][7];
char gc[3][11];
struct s12 gs[4], *gp = &gs[2];
short *gq = &((short *)gs)[5];

int main(void)
{
	long l[4][5];
	row6_t *rows;
	short grid[4][6];
	row_t r[5], *rp = r;
	char *names[4], **np = names;
	struct s12 *p = gs, *q;
	int i, sum = 0, cond = 1;
	int k[6] = {1, 2, 3, 4, 5, 6}, *kp = k;
	unsigned char bytes[8] = {1, 2, 3, 4, 5, 6, 7, 8}, *b = bytes;

	TRY(char); TRY(signed char); TRY(unsigned char); TRY(_Bool); TRY(short); TRY(unsigned short);
	TRY(int); TRY(unsigned); TRY(long); TRY(unsigned long); TRY(float); TRY(double);
	TRY(long double); TRY(__int128); TRY(char *); TRY(struct s12 *);
	TRY(struct f2); TRY(struct nest4); TRY(struct s3); TRY(struct s12); TRY(struct s24); TRY(struct s7); TRY(union u6);

	printf("%d %d %d\n", D(&ga[1], ga), D(&ga[2][3], ga), D(ga[4], ga));
	printf("%d %d %d\n", D(&gc[1], gc), D(&gc[2][3], gc), D(gc + 2, gc));
	printf("%d %d %d\n", D(&l[1], l), D(&l[2][3], l), D(l[3] + 1, l));
	rows = grid; rows++; printf("%d %d\n", D(rows, grid), D(&rows[1][2], grid));
	rp += 2; printf("%d %d %d\n", D(rp, r), D(*rp + 1, r), (int)(rp - r));
	np++; printf("%d %d\n", D(np, names), (int)(np - names));
	printf("%d %d %d\n", D(gp, gs), D(gq, gs), (int)(gp - gs));
	q = cond ? p + 1 : p; printf("%d\n", D(q, p));
	q = cond ? gs : gp; printf("%d\n", D(q, gs));
	printf("%d %d\n", *(cond ? k : kp + 1), (cond ? kp + 2 : k)[1]);

	for (i = 0; i < 6; i++) sum = sum * 10 + *kp++;
	printf("%d %d\n", sum, (int)(kp - k));
	while (kp > k) sum += *--kp;
	printf("%d\n", sum);
	printf("%d %d %d %d\n", *b++, *++b, (*b)++, ++*b);
	printf("%d %d %d %d\n", bytes[0], bytes[1], bytes[2], bytes[3]);
	for (p = gs, i = 0; p < gs + 4; p++, i++) { p->a = i; p->b = i * 10; p->c = -i; }
	for (i = 0; i < 4; i++) printf("%d,%d,%d ", gs[i].a, (gs + i)->b, (*(gs + i)).c);
	printf("%d\n", ((int *)gs)[7]);
	for (i = 0; i < 35; i++) (&ga[0][0])[i] = i;
	printf("%d %d %d %d\n", ga[1][0], ga[4][6], *(*(ga + 2) + 3), *ga[3]);
	return 0;
}
