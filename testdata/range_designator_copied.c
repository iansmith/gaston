/* gcc's own: where an initializer with a range designator gives a struct or
   union a braced value that is not constant, the value is copied to the
   objects of the range; what later initializes a part of one of them starts
   from zero there. It does not if the value is constant (k, uf), or if the
   range is of one element. */
int printf(const char *, ...);
struct p { int x, y; };
union u { int i; struct p p; long l; };
struct r { struct p f; union u u; int k; struct p g[2]; };
struct w { struct p only; };
int n1 = 101;
#define D(a) do { for (int i_ = 0; i_ < 4; i_++) printf("%d,%d,%d,%d,%d,%d,%d,%d,%d ", a[i_].f.x, a[i_].f.y, a[i_].u.p.x, a[i_].u.p.y, a[i_].k, a[i_].g[0].x, a[i_].g[0].y, a[i_].g[1].x, a[i_].g[1].y); printf("\n"); } while (0)
#define W(a) do { for (int i_ = 0; i_ < 4; i_++) printf("%d,%d ", a[i_].only.x, a[i_].only.y); printf("\n"); } while (0)
int main(void) {
	struct r a[4] = { [0 ... 3].f = { n1, 2 }, [1].k = 3, [2].f.y = 4, [3].u.i = 5 };
	struct r b[4] = { [0 ... 3].f = { n1, 2 }, [1 ... 2].f.x = 6, [3] = { .k = 1 } };
	struct r c[4] = { [0 ... 3].g[0 ... 1] = { n1, 2 }, [1].g[1].y = 3, [2].g[0 ... 1].x = 4, [3].g = { [1].y = 5 } };
	struct r d[4] = { [1].g[0 ... 1] = { n1, 2 }, [1].g[1].y = 3, [0 ... 3].u.p = { 7, n1 }, [0 ... 1].u.p.y = 8, [2].u.i = 9 };
	struct r e[4] = { [0 ... 3].f = { 1, n1 }, [0 ... 3].f.x = 6, [0 ... 2].g[1] = { n1, n1 }, [1 ... 3].g[1].x = 7 };
	struct r f[4] = { [0 ... 3] = { .f = { n1, 2 }, .k = n1 }, [1].f.y = 3, [2].k = 4 };
	struct r g[4] = { [0 ... 3] = { { n1, 2 }, .g = { { n1, 3 }, { 4, 5 } } }, [1].g[1].y = 6, [2 ... 3].f = { n1, n1 }, [3].f.x = 7, [3].g[0].x = 8 };
	struct w h[4] = { [0 ... 3].only = { n1, 2 }, [1].only.y = 3 };
	struct w i[4] = { [0 ... 3] = { { n1, 2 } }, [1].only.y = 3 };
	struct w j[4] = { [0 ... 3] = { n1, 2 }, [1].only.y = 3, [2].only = { 4 } };
	struct w k[4] = { [0 ... 3].only = { 1, 2 }, [1].only.y = 3, [2 ... 3].only = { n1, 2 }, [3].only.x = 4 };
	struct r uc[4] = { [2 ... 3].u = { .p = { n1 + 2, n1 } }, [3].u.p.x = n1 };
	struct r ud[4] = { [2 ... 3].u = { .p = { 7, n1 } }, [3].u.p.x = n1 };
	struct r ue[4] = { [2 ... 3].u = { .p = { n1 + 2, 9 } }, [3].u.p.x = n1 };
	struct r uf[4] = { [2 ... 3].u = { .p = { 7, 9 } }, [3].u.p.x = n1 };
	struct r ug[4] = { [2 ... 3].u = { .p = { 7, n1 } }, [2].u.p.x = n1 };
	struct r uh[4] = { [2 ... 3] = { .u = { .p = { 7, n1 } } }, [3].u.p.x = n1 };
	struct r ui[4] = { [1 ... 3].u = { .p = { 7, n1 } }, [2].u.p.x = n1 };
	struct r uj[4] = { [1 ... 3].u.p = { 7, n1 }, [2].u.p.x = n1 };
	struct r uk[4] = { [1 ... 1].u.p = { 7, n1 }, [1].u.p.x = n1, [2 ... 2] = { .f = { n1, 2 }, .k = n1 }, [2].f.y = 3 };
	struct r big[3000] = { [0 ... 2999].f = { n1, 2 }, [0 ... 2999].u.p = { 7, n1 }, [1000 ... 1999].f.y = 3, [1500].u.p.x = 4, [2000 ... 2999] = { .k = n1 } };
	long sum = 0;
	for (int i = 0; i < 3000; i++) sum += (big[i].f.x + big[i].f.y * 3 + big[i].u.p.x * 5 + big[i].u.p.y * 7 + big[i].k * 11) * (i % 7 + 1);
	D(a); D(b); D(c); D(d); D(e); D(f); D(g); W(h); W(i); W(j); W(k);
	D(uc); D(ud); D(ue); D(uf); D(ug); D(uh); D(ui); D(uj); D(uk);
	printf("%ld\n", sum);
	return 0;
}
