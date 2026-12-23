// Typedef declarations: lists, pointers, functions, and types defined in the
// typedef itself, at file and at block scope.
int printf(const char *, ...);

typedef struct x { int v; struct x *next; } *xp;
typedef struct y { char c; long l; } y_t, *yp, **ypp;
typedef struct { short s; } const *cp, plain;
typedef enum { RED, GREEN = 4, BLUE } color, *colorp;
typedef enum shade { DARK = 7 } shade_t;
typedef union { int i; char c[4]; } u_t;
typedef int handler(int), (*handlerp)(int), num;
typedef handler *(*getter)(int);
typedef unsigned long size;
typedef unsigned long size; // the same type again
typedef struct x xs;
typedef struct x xs;
struct later;
typedef struct later later_t, *laterp;
struct later { int z; laterp self; };

static num twice(num n) { return 2 * n; }
static handler *get(int unused) { return twice; }

int main(void) {
	struct x x1 = {1, 0}, x2 = {2, &x1};
	xp p = &x2;
	xs copy = *p->next;
	printf("%d %d %d\n", p->v, p->next->v, copy.v);
	y_t y = {'y', 9};
	yp q = &y;
	ypp qq = &q;
	printf("%c %ld %d\n", q->c, (*qq)->l, (int)sizeof(y_t));
	plain s = {-5};
	cp sp = &s;
	printf("%d %d\n", sp->s, (int)sizeof(plain));
	color c = BLUE;
	colorp cptr = &c;
	shade_t sh = DARK;
	printf("%d %d %d\n", *cptr, GREEN, sh);
	u_t u;
	u.i = 0x01020304;
	printf("%d\n", u.c[0]);
	handler *h = twice;
	handlerp hp = h;
	getter g = get;
	printf("%d %d %d\n", h(1), hp(2), g(0)(3));
	later_t l = {6, &l};
	laterp lp = &l;
	printf("%d\n", lp->self->z);

	typedef struct pair { int a, b; } pair, *pairp;
	pair pr = {10, 20};
	pairp pp = &pr;
	printf("%d %d\n", pp->a, pp->b);
	typedef char num; // hides the one at file scope
	num n = 'n';
	printf("%c %d\n", n, (int)sizeof(num));
	{
		int size = 3, pair = 4;
		printf("%d\n", size * pair);
	}
	printf("%d\n", (int)sizeof(size));
	return 0;
}
