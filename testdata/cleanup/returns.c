/* __attribute__((cleanup)) and values: a return statement and a statement
   expression have their value before the cleanups run, so a cleanup that
   changes its variable does not change the value. */
#include <stdio.h>

#define C(f) __attribute__((cleanup(f)))

struct small { int a, b; };
struct big { long v[6]; };
struct fp { double x, y; };

static void zero_int(int *p) { printf("[int %d]", *p); *p = -1; }
static void zero_long(long *p) { printf("[long %ld]", *p); *p = -1; }
static void zero_double(double *p) { printf("[double %g]", *p); *p = -1; }
static void zero_float(float *p) { printf("[float %g]", (double)*p); *p = -1; }
static void zero_char(char *p) { printf("[char %c]", *p); *p = '?'; }
static void zero_ptr(const char **p) { printf("[ptr %s]", *p); *p = "changed"; }
static void zero_small(struct small *p) { printf("[small %d %d]", p->a, p->b); p->a = p->b = -1; }
static void zero_big(struct big *p) { printf("[big %ld %ld]", p->v[0], p->v[5]); p->v[0] = p->v[5] = -1; }
static void zero_fp(struct fp *p) { printf("[fp %g %g]", p->x, p->y); p->x = p->y = -1; }
static void zero_wide(__int128 *p) { printf("[wide %ld]", (long)*p); *p = -1; }
static void zero_cplx(_Complex double *p) { printf("[complex %g %g]", __real__ *p, __imag__ *p); *p = -1; }
static void bump(int **p) { **p += 1000; }

static int ret_int(void) { int v C(zero_int) = 42; return v; }
static long ret_long(void) { long v C(zero_long) = 1L << 40; return v; }
static double ret_double(void) { double v C(zero_double) = 2.5; return v; }
static float ret_float(void) { float v C(zero_float) = 1.5f; return v; }
static char ret_char(void) { char v C(zero_char) = 'c'; return v; }
static const char *ret_ptr(void) { const char *v C(zero_ptr) = "kept"; return v; }
static struct small ret_small(void) { struct small v C(zero_small) = {3, 4}; return v; }
static struct big ret_big(void) { struct big v C(zero_big) = {{5, 0, 0, 0, 0, 6}}; return v; }
static struct fp ret_fp(void) { struct fp v C(zero_fp) = {7.5, 8.5}; return v; }
static __int128 ret_wide(void) { __int128 v C(zero_wide) = 99; return v; }
static _Complex double ret_cplx(void) { _Complex double v C(zero_cplx) = __builtin_complex(1.0, 2.0); return v; }
static int ret_expr(void) { int v C(zero_int) = 20; return v * 2 + 2; }
static int ret_member(void) { struct small v C(zero_small) = {11, 12}; return v.b; }
/* The cleanup changes what the pointer points to, which is not the variable. */
static int ret_through(void) { int n = 42; int *p C(bump) = &n; return n; }
static void ret_void(void) { int v C(zero_int) = 13; return; }
static void ret_call(void);
static void told(const char **p) { printf("[%s]", *p); }
static void after(const char *what) { printf("<%s>", what); }
static void ret_call(void) { const char *v C(told) = "after the call"; return after("call"); }

static int nested(int how)
{
	int outer C(zero_int) = 1;
	for (int i C(zero_int) = 2; ; i++) {
		int inner C(zero_int) = 3;
		switch (how) {
		case 0:
			return inner + i + outer; /* 6, then 3, 2, 1 */
		default: {
			int deep C(zero_int) = 4;
			if (how == 1)
				return deep * 10;
		}
		}
		return -5;
	}
}

int main(void)
{
	struct small s;
	struct big b;
	struct fp f;
	_Complex double z;
	printf(" %d\n", ret_int());
	printf(" %ld\n", ret_long());
	printf(" %g\n", ret_double());
	printf(" %g\n", (double)ret_float());
	printf(" %c\n", ret_char());
	printf(" %s\n", ret_ptr());
	s = ret_small(); printf(" %d %d\n", s.a, s.b);
	b = ret_big(); printf(" %ld %ld\n", b.v[0], b.v[5]);
	f = ret_fp(); printf(" %g %g\n", f.x, f.y);
	printf(" %ld\n", (long)ret_wide());
	z = ret_cplx(); printf(" %g %g\n", __real__ z, __imag__ z);
	printf(" %d\n", ret_expr());
	printf(" %d\n", ret_member());
	printf(" %d\n", ret_through());
	ret_void(); printf("\n");
	ret_call(); printf("\n");
	printf(" %d\n", nested(0));
	printf(" %d\n", nested(1));
	printf(" %d\n", nested(2));
	/* Statement expressions. */
	printf(" %d\n", ({ int v C(zero_int) = 42; v; }));
	printf(" %g\n", ({ double v C(zero_double) = 4.5; v; }));
	s = ({ struct small v C(zero_small) = {21, 22}; v; }); printf(" %d %d\n", s.a, s.b);
	printf(" %ld\n", (long)({ __int128 v C(zero_wide) = 77; v; }));
	printf(" %d\n", ({ int v C(zero_int) = 5; int w C(zero_int) = 6; v + w; }) * 2);
	({ int v C(zero_int) = 8; (void)v; }); printf("\n");
	return 0;
}
