/* The other file of runtime_main.c, which another compiler may compile: the
   arithmetic, and its half of what the threads do. */
#include "runtime.h"

/* ── 128 bits ────────────────────────────────────────────────────────────── */

wide wide_div(wide a, wide b) { return a / b; }
wide wide_mod(wide a, wide b) { return a % b; }
uwide uwide_div(uwide a, uwide b) { return a / b; }
uwide uwide_mod(uwide a, uwide b) { return a % b; }
wide wide_mul(wide a, wide b) { return a * b; }
wide wide_shift(wide a, int by) { return by < 0 ? a >> -by : (wide)((uwide)a << by); }
double wide_to_double(wide a) { return a; }
float uwide_to_float(uwide a) { return a; }
long double wide_to_long_double(wide a) { return a; }
wide double_to_wide(double d) { return d; }
uwide float_to_uwide(float f) { return f; }
wide long_double_to_wide(long double d) { return d; }

/* ── long double: 16 bytes on Linux, a double on macOS ───────────────────── */

long double ld_mix(long double a, long double b) { return (a + b) * (a - b) / b; }
int ld_order(long double a, long double b) { return (a < b) + 2 * (a == b) + 4 * (a > b) + 8 * (a != b); }
long double ld_from(int i, unsigned long u, double d, float f) { return (long double)i + u + d + f; }
long ld_to_long(long double a) { return a; }
unsigned ld_to_unsigned(long double a) { return a; }
double ld_to_double(long double a) { return a; }

/* ── complex ─────────────────────────────────────────────────────────────── */

double _Complex c_mul(double _Complex a, double _Complex b) { return a * b; }
double _Complex c_div(double _Complex a, double _Complex b) { return a / b; }
float _Complex cf_mul(float _Complex a, float _Complex b) { return a * b; }
float _Complex cf_div(float _Complex a, float _Complex b) { return a / b; }
long double _Complex cl_mul(long double _Complex a, long double _Complex b) { return a * b; }
long double _Complex cl_div(long double _Complex a, long double _Complex b) { return a / b; }

/* ── a jump ──────────────────────────────────────────────────────────────── */

void jump_back(jmp_buf where, int depth, int with)
{
	volatile int here = depth; /* a frame that the jump leaves */
	if (here < 0)
		return; /* never: without a way back gcc warns of endless calls */
	if (here == 0)
		longjmp(where, with);
	jump_back(where, here - 1, with);
}

/* ── threads: the __sync_ forms; runtime_main.c has the __atomic_ ones ───── */

long shared_sum;
unsigned shared_bits;
unsigned short shared_count;
uwide shared_wide = ((uwide)1 << 64) - 5000; /* the count carries into the upper half */
unsigned char shared_lock;
long guarded;

void other_round(int round)
{
	__sync_fetch_and_sub(&shared_sum, 1);
	__sync_xor_and_fetch(&shared_bits, (unsigned)round * 2 + 1);
	for (;;) {
		unsigned short seen = shared_count;
		if (__sync_bool_compare_and_swap(&shared_count, seen, (unsigned short)(seen + 1)))
			break;
	}
	for (uwide seen = shared_wide;;) {
		uwide was = __sync_val_compare_and_swap(&shared_wide, seen, seen + 3);
		if (was == seen)
			break;
		seen = was;
	}
	while (__sync_lock_test_and_set(&shared_lock, 1))
		sched_yield();
	guarded += 2;
	__sync_lock_release(&shared_lock);
}
