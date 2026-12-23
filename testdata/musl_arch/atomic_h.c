/* musl's own src/internal/atomic.h on top of the overlay: the operations it
 * derives in C must come out right too. Needs the vendored musl tree. */
#include "util.h"
#include "atomic.h"

static struct { int lo, v, hi; } w;
static struct { uint64_t v; } d;

void _start_c(long *p)
{
	w.lo = 11; w.hi = 22;
	w.v = 0xff; a_and(&w.v, 0x3c); check("a_and", w.v, 0x3c);
	a_or(&w.v, 0x81);  check("a_or", w.v, 0xbd);
	a_inc(&w.v);       check("a_inc", w.v, 0xbe);
	a_dec(&w.v);       check("a_dec", w.v, 0xbd);
	a_spin();
	check("guard", w.lo == 11 && w.hi == 22, 1);
	d.v = 1; a_or_l(&d.v, 0x500000000); check("a_or_l", d.v, 0x500000001);
	check("a_ctz_l", a_ctz_l(0x100000000), 32);
	finish();
}
