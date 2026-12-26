#include "transparent.h"
void putl(long v);

static int count;
static int *next(int *p) { count++; return p; }

int main(void)
{
	int i = 7, j = 8; char c = 9; const int k = 6;
	ptr p; num n; wide w; mixed m; cut t; ref r; union al u; struct ff f;
	struct s3 s3 = {{1, 2, 3}}; struct big big = {{4, 5, 6}}; struct bytes3 b3 = {{7, 8, 9}};
	struct pair pr = {3, 4};
	long (*fp)(int, ptr, ptr) = f_ptr;

	p.i = &j;
	putl(f_ptr(1, &i, &c)); putl(f_ptr(2, p, &c)); putl(f_ptr(3, &k, (void *)&c));
	putl(fp(4, next(&j), &c)); putl(count);
	putl(f_num(5L, 6, (char)7)); putl(f_num(-5L, -6, (char)7));
	n.l = 11; putl(f_num(n, 12, (char)13));
	w.p.a = 1; w.p.b = 2;
	putl(f_wide(9, w, 5)); putl(f_wide(9, pr, 5)); putl(f_wide(9, (__int128)6, 5));
	f.x = 1.0f; f.y = 2.0f; m.f = f;
	putl(f_mixed(3.0f, m, 4, 5.0f)); putl(f_mixed(3.0f, f, 4, 5.0f)); putl(f_mixed(3.0f, 0x400000003f800000, 4, 5.0f));
	t.s = s3; putl(f_cut(8, t, 9)); putl(f_cut(8, s3, 9));
	r.s = big; putl(f_ref(8, r, 9)); putl(f_ref(8, r, 9)); putl(f_ref(8, big, 9)); putl(big.a[0]);
	u.s = b3; putl(f_al(1, u, 2)); putl(f_al(1, b3, 2));
	f.x = 1.5f; f.y = -2.5f; m.f = f;
	putl(f_stack(1, 2, 3, 4, 5, 6, 7, pr, 21, &i, f, 22)); putl(f_stack(1, 2, 3, 4, 5, 6, 7, w, 21L, p, m, 22));
	putl(f_fstack(1, 2, 3, 4, 5, 6, 7, f, m, 3.5f));
	n = r_num(21L); putl(n.l); putl(r_num(n).l);
	putl(f_old(5, &i, w));
	putl(f_va(3, &i, p, p, 44)); putl(f_plain(&i, 6));
	return 0;
}
