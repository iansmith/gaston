/* asm with an empty template: an output tied to an input receives its value,
 * and the barrier idioms change nothing. */
#include <stdio.h>

struct pair { long a, b; };
struct bits { unsigned lo : 3, mid : 5; signed hi : 6; };

int g = 5;
static int calls;
static int next(void) { return ++calls; }
static int *slot(int *p) { calls += 10; return p; }

static double hide(double d) { __asm__ ("" : "=w"(d) : "0"(d)); return d; }

#define opaque(x) ({ __typeof__(x) v_; __asm__ volatile ("" : "=r"(v_) : "0"(x)); v_; })

int main(void)
{
	int *p = 0;
	asm("" : "=r"(p) : "0"(&g));
	printf("%d\n", p ? *p : -1);

	long a = 1, b = 2, c = 3;
	asm("" : "=r"(a), "=r"(b) : "0"(b), "1"(a));
	printf("%ld %ld\n", a, b);
	__asm__ __volatile__ ("" : "=r"(a), "=r"(b), "=r"(c) : "2"(a), "0"(b), "1"(c));
	printf("%ld %ld %ld\n", a, b, c);
	asm("" : [out] "=r"(a), [two] "=&r"(b) : "[two]"(40L), "[out]"(30L));
	printf("%ld %ld\n", a, b);

	int neg = -7;
	unsigned int big = 4000000000u;
	long wide;
	asm("" : "=r"(wide) : "0"((long)neg));
	printf("%ld\n", wide);
	asm("" : "=r"(wide) : "0"((unsigned long)big));
	printf("%ld\n", wide);

	float f = 1.5f, h;
	asm("" : "=w"(h) : "0"(f));
	printf("%g %g\n", h, hide(-0.0));

	struct pair s = { 11, 22 }, t = { 0, 0 };
	asm("" : "=r"(t) : "0"(s));
	printf("%ld %ld\n", t.a, t.b);

	struct bits bf = { 1, 2, -3 };
	asm("" : "=r"(bf.mid), "=r"(bf.hi) : "0"(21), "1"(-20));
	printf("%d %d %d\n", bf.lo, bf.mid, bf.hi);

	int arr[3] = { 7, 8, 9 };
	int *q = arr;
	asm("" : "=r"(*q++) : "0"(70));
	printf("%d %d %d\n", arr[0], arr[1], (int)(q - arr));
	calls = 0;
	asm("" : "=r"(*slot(arr + 2)) : "0"(100));
	printf("%d %d\n", arr[2], calls);

	int m = 6;
	asm("" : "=m"(m) : "m"(m));
	asm("" : "+m"(m) : "r"(&m) : "memory");
	asm volatile ("" ::: "memory");
	asm("" : : "r"(next()), "r"(next()));
	asm("");
	asm volatile inline ("" : "+r"(m));
	printf("%d %d\n", m, calls);
	if (m == 0)
		asm("" : "=r"(m) : "0"(1));
	else
		asm("" : "+r"(m), "=r"(a) : "1"(m + 1L));
	printf("%d %ld\n", m, a);
	printf("%d %s\n", opaque(m) + 1, opaque(&"text"[1]));
	return 0;
}

asm("");
