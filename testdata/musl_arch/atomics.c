/* Every atomic primitive: returned value, stored value, and neighbouring
 * memory left alone. Operands use high bits so a 32/64-bit mixup shows.
 * The 32-bit targets are struct fields because gaston gives an int outside a
 * struct an 8-byte slot, while the primitives access 4 bytes as C requires. */
#include "util.h"
#include "atomic_arch.h"

static struct { int lo, v, hi; } w;
static uint64_t d[3];
static void *pp[3];

static void set32(int v) { w.lo = 0x11111111; w.v = v; w.hi = 0x22222222; }
static void set64(uint64_t v) { d[0] = 0x1111111111111111; d[1] = v; d[2] = 0x2222222222222222; }

static void check32(const char *what, int ret, int wantret, int wantmem)
{
	check(what, ret, wantret);
	check(" mem", w.v, wantmem);
	check(" guard", w.lo == 0x11111111 && w.hi == 0x22222222, 1);
}

static void check64(const char *what, uint64_t wantmem)
{
	check(what, d[1], wantmem);
	check(" guard", d[0] == 0x1111111111111111 && d[2] == 0x2222222222222222, 1);
}

void _start_c(long *p)
{
	int x = 1, y = 2;
	void *r;

	set32(5);   check32("cas hit", a_cas(&w.v, 5, 9), 5, 9);
	set32(5);   check32("cas miss", a_cas(&w.v, 6, 9), 5, 5);
	set32(-1);  check32("cas hit negative", a_cas(&w.v, -1, -7), -1, -7);
	set32(-3);  check32("cas miss negative", a_cas(&w.v, 3, 8), -3, -3);
	set32(-1);
	if (a_cas(&w.v, -1, 0) == -1) put("cas == -1 ok\n");
	else { put("cas == -1 FAIL\n"); failures++; }

	set32(4);   check32("swap", a_swap(&w.v, -8), 4, -8);
	check32("swap back", a_swap(&w.v, 4), -8, 4);

	set32(40);  check32("fetch_add", a_fetch_add(&w.v, 2), 40, 42);
	set32(0);   check32("fetch_add neg", a_fetch_add(&w.v, -1), 0, -1);
	set32(0x7fffffff);
	check32("fetch_add wrap", a_fetch_add(&w.v, 1), 0x7fffffff, -2147483647 - 1);

	set32(0x0ff0);     check32("fetch_and", a_fetch_and(&w.v, 0x00ff), 0x0ff0, 0x00f0);
	set32(-1);         check32("fetch_and high", a_fetch_and(&w.v, 0x7fffffff), -1, 0x7fffffff);
	set32(0x0ff0);     check32("fetch_or", a_fetch_or(&w.v, 0xf00f), 0x0ff0, 0xffff);
	set32(1);          check32("fetch_or high", a_fetch_or(&w.v, -2147483647 - 1), 1, -2147483647);

	set64(0xffff0000ffff0000);
	a_and_64(&d[1], 0xff00ff00ff00ff00);
	check64("and_64", 0xff000000ff000000);
	set64(0x8000000000000001);
	a_or_64(&d[1], 0x4000000200000000);
	check64("or_64", 0xc000000200000001);

	pp[0] = pp[2] = &x;
	pp[1] = &x;
	r = a_cas_p(&pp[1], &x, &y);
	check("cas_p hit", r == &x && pp[1] == &y, 1);
	r = a_cas_p(&pp[1], &x, 0);
	check("cas_p miss", r == &y && pp[1] == &y, 1);
	/* pointers that agree in the low 32 bits must not compare equal */
	pp[1] = (void *)0x100000010;
	r = a_cas_p(&pp[1], (void *)0x200000010, &x);
	check("cas_p high miss", (long)r, 0x100000010);
	check("cas_p high kept", (long)pp[1], 0x100000010);
	r = a_cas_p(&pp[1], (void *)0x100000010, (void *)0x300000020);
	check("cas_p high hit", (long)r, 0x100000010);
	check("cas_p high mem", (long)pp[1], 0x300000020);
	check("cas_p guard", pp[0] == &x && pp[2] == &x, 1);

	a_barrier();
	put("barrier ok\n");

	check("ctz 1", a_ctz_64(1), 0);
	check("ctz bit 40", a_ctz_64(0xff0000000000), 40);
	check("ctz bit 63", a_ctz_64(0x8000000000000000), 63);
	check("ctz 0", a_ctz_64(0), 64);
	check("clz 1", a_clz_64(1), 63);
	check("clz bit 40", a_clz_64(0x10000000000), 23);
	check("clz bit 63", a_clz_64(0x8000000000000000), 0);
	check("clz 0", a_clz_64(0), 64);
	finish();
}
