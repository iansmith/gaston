/* typeof(expr) in declarations and casts takes the full type of expr,
   including pointers, structs and functions. */
extern int printf(const char *fmt, ...);

struct pt { long x, y; };

double half(double x) { return x / 2; }
static struct pt *pick(struct pt *p, int i) { return p + i; }
extern __typeof(half) half_alias __attribute__((__alias__("half")));
extern __typeof(pick) pick_alias __attribute__((__alias__("pick")));

int main(void) {
	struct pt p;
	double d = 2.5;
	__typeof(d) e = d * 3;
	__typeof(p) q;
	__typeof(&p) pp = &p;
	__typeof(d) *dp = &d;
	__typeof(half) *fp = half;
	p.x = 3;
	p.y = 4;
	q = p;
	printf("%g %ld %ld %g\n", e, q.x, pp->y, *dp);
	printf("%g %g\n", half_alias(5.0), fp(7.0));
	printf("%ld\n", pick_alias(&p, 0)->y);
	printf("%g\n", (__typeof(d))7 / 2);
	return 0;
}
