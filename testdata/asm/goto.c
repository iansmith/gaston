#include <stdio.h>
#include <string.h>
#include <alloca.h>

#define N __attribute__((noinline))

/* branches of every kind, forward */
N int cbz(int x) { asm goto("cbz %w0, %l1" :: "r"(x) :: zero); return 1; zero: return 0; }
N int cbnz(long x) { __asm__ __volatile__ goto("cbnz %0, %l[set]" : : "r"(x) : "cc" : set); return 0; set: return 1; }
N int tbnz(unsigned long x) { asm inline goto("tbnz %0, %1, %l2" :: "r"(x), "i"(40) :: set); return 0; set: return 1; }
N int cond(long a, long b)
{
	asm goto("cmp %0, %1\n\tb.lt %l2\n\tb.eq %l[same]" :: "r"(a), "r"(b) : "cc" : less, same);
	return 1;
less:	return -1;
same:	return 0;
}
N int always(void) { asm goto("b %l0" :::: out); return 1; out: return 2; }
N int nojump(void) { asm goto("" :::: out); return 1; out: return 2; }
N int through(void) { asm volatile goto("adr x9, %l0\n\tbr x9" ::: "x9" : out); return 1; out: return 2; }

/* the numbers of the operands: "+" counts twice */
N int numbers(int a, int b, int c)
{
	/* 0 a, 1 b, 2 c, 3 a again, 4 b again, 5 x, 6 y */
	asm goto("add %w0, %w3, %w2\n\tadd %w1, %w4, #1\n\tcbz %w4, %l5\n\ttbnz %w0, #31, %l[y]"
		 : "+r"(a), "+r"(b) : "r"(c) : "cc" : x, y);
	return a * 100 + b;
x:	return a * 100 + b + 10000;
y:	return a * 100 + b + 20000;
}
N int named(int a) { asm goto("cbz %w[v], %l[t]\n\tb %l2" :: [v]"r"(a) :: t, u); return 0; t: return 1; u: return 2; }
N int unmodified(int a) { asm goto("cbz %w0, %1\n\tcbnz %w0, %x2" :: "r"(a) :: t, u); return 0; t: return 1; u: return 2; }

/* outputs, on every way out */
struct pair { int a, b; };
struct bits { int lo : 5; unsigned hi : 9; };
static long global;
N long outputs(long x, int *p, struct pair *s, struct bits *f)
{
	double d; float g; char c; struct pair t;
	asm goto("add %0, %6, #1\n\tmov %w1, #2\n\tstr %w1, %2\n\tmov %3, #0x3ff8000000000000\n\tfmov %s4, #2.0\n\tmov %w5, #0x141\n\t"
		 "tbnz %6, #0, %l[odd]\n\ttbnz %6, #1, %l[two]"
		 : "=&r"(global), "=&r"(*p), "=m"(s->b), "=&r"(d), "=&w"(g), "=&r"(c) : "r"(x) :: odd, two);
	return global + *p * 10 + s->b * 100 + (long)(d * 1000) + (long)(g * 10000) + c * 1000000L;
odd:
	asm goto("mov %w0, #-3\n\tmov %w1, #300\n\tmov %x2, #6\n\tmovk %x2, #7, lsl #32\n\tcbz xzr, %l3" : "=&r"(f->lo), "=&r"(f->hi), "=&r"(t) ::: got);
	return 1;
got:
	return -(global + *p * 10 + s->b * 100 + (long)(d * 1000) + (long)(g * 10000) + c * 1000000L) * 10 + f->lo + f->hi + t.a * t.b;
two:
	return 2 + global;
}

/* registers that the function has to keep, integer and floating */
N long keeps(int x)
{
	long r;
	asm goto("mov x19, #1\n\tmov x20, #2\n\tmov x28, #3\n\tfmov d8, #1.0\n\tfmov d15, #1.0\n\tadd %0, x19, x20\n\tcbz %w1, %l2"
		 : "=&r"(r) : "r"(x) : "x19", "x20", "x28", "d8", "d15" : l);
	return r;
l:	return r + 100;
}
N long caller(int x)
{
	register long a asm("x19") = 11, b asm("x20") = 12, c asm("x28") = 13;
	register double d asm("d8") = 2.5, e asm("d15") = 3.5;
	long r = 0;
	asm("" : "+r"(a), "+r"(b), "+r"(c), "+w"(d), "+w"(e));
	r = keeps(x);
	asm("" : "+r"(a), "+r"(b), "+r"(c), "+w"(d), "+w"(e));
	return r * 1000 + a + b + c + (long)(d + e);
}
N long bound(long x)
{
	register long v asm("x5") = x, w asm("x21") = 3;
	asm goto("add x5, x5, x21\n\tadd x21, x21, #1\n\tcbnz x5, %l4" : "+r"(v), "+r"(w) ::: l);
	return v + w;
l:	return v * 10 + w;
}

/* jumps back, out of loops and switches, several to one label */
N int loops(int n)
{
	int i = 0, sum = 0;
again:
	i++;
	sum += i;
	asm goto("cmp %w0, %w1\n\tb.lt %l2" :: "r"(i), "r"(n) : "cc" : again);
	for (;;) {
		int j;
		for (j = 0; j < 10; j++) {
			asm goto("cbz %w0, %l1" :: "r"(j - 7) :: out);
			if (j > 7)
				asm goto("b %l0" :::: out);
			switch (j) {
			case 3:
				asm goto("cbnz %w0, %l1" :: "r"(n) :: next);
				sum += 1000;
			}
			sum += 100;
		next:;
		}
	}
out:
	return sum;
}
N int retry(int *p)
{
	int old, tmp, tries = 0;
top:
	tries++;
	asm goto("ldxr %w0, %2\n\tadd %w0, %w0, #5\n\tstxr %w1, %w0, %2\n\tcbnz %w1, %l[top]\n\ttbz %w0, #4, %l[top]"
		 : "=&r"(old), "=&r"(tmp), "+Q"(*p) :: "memory" : top);
	return old * 100 + tries;
}

/* a label that only an asm goto reaches; what follows is not reached */
extern void does_not_exist(void);
N int only(int x)
{
	asm goto("cbz %w0, %l1\n\tb %l2" :: "r"(x) :: a, b);
	__builtin_unreachable();
	if (0) {
		does_not_exist();
a:		return 10;
	}
	return 11;
	while (0) {
b:		x++;
	}
	return 20 + x;
}

/* __label__, a statement expression, a macro used twice, a type's name */
#define is_zero(x) ({ __label__ yes, end; int r_; asm goto("cbz %w0, %l[yes]" :: "r"(x) :: yes); r_ = 0; goto end; yes: r_ = 1; end: r_; })
N int macro(int x, int y) { return is_zero(x) * 2 + is_zero(y); }
typedef int T;
N int type_name(T x) { asm goto("cbz %w0, %l[T]" :: "r"(x) :: T); return 1; T: return 0; }
static inline __attribute__((always_inline)) int inl(int x) { asm goto("cbz %w0, %l1" :: "r"(x) :: l); return 5; l: return 6; }

/* variable length arrays */
N long vla(int n)
{
	long sum = 0;
	int k = 0;
again:
	if (k++ < 1000) {
		char v[n];
		memset(v, k, n);
		sum += v[n - 1];
		{
			long w[n];
			w[n - 1] = k;
			asm goto("tbnz %w0, #0, %l1" :: "r"(k) :: again);
			sum += w[n - 1] & 1;
			asm goto("tbnz %w0, #1, %l1" :: "r"(k) :: inner);
			sum += 2;
		}
		sum += 4;
	inner:
		sum += v[0] == v[n - 1];
		asm goto("b %l0" :::: again);
	}
	return sum;
}

/* gcc calls no cleanup on such a jump, and does on all others */
static int cleaned;
static void clean(int *p) { cleaned += *p; }
N int cleanup(int x)
{
	{
		__attribute__((cleanup(clean))) int v = 1;
		asm goto("cbz %w0, %l1" :: "r"(x) :: out);
		{
			__attribute__((cleanup(clean))) int w = 10;
			asm goto("tbnz %w0, #1, %l1" :: "r"(x) :: here);
		}
	here:;
	}
out:
	return cleaned;
}

/* values around the jump: temporaries of the expression, large objects */
struct big { long v[8]; };
N struct big make(long x) { struct big b; int i; for (i = 0; i < 8; i++) b.v[i] = x + i; return b; }
N long temps(long x)
{
	long r = 3 * make(x).v[2] + ({ long t; asm goto("add %0, %1, #1\n\ttbz %1, #0, %l2" : "=&r"(t) : "r"(make(x + 1).v[1]) :: even); t *= 2; even: t; }) * make(x + 5).v[0];
	{ struct big a = make(x); asm goto("cbz %0, %l1" :: "r"(a.v[7]) :: l); r += a.v[7]; }
	{ struct big b = make(x + 100); r += b.v[1]; }
l:	return r;
}

/* the label in data, and in another section */
N __attribute__((noclone)) int table(int i)
{
	const void *to;
	asm goto(".pushsection .data.rel.ro,\"aw\"\n\t.balign 8\n.Ltab:\n\t.quad %l1, %l2, %l3\n\t.popsection\n\t"
		 "adrp x9, .Ltab\n\tadd x9, x9, :lo12:.Ltab\n\tldr x9, [x9, %w0, sxtw #3]\n\tbr x9" :: "r"(i) : "x9", "memory" : a, b, c);
	__builtin_unreachable();
a:	return 1;
b:	return 2;
c:	return 3;
}
N __attribute__((section(".text.other"))) int section(int x) { asm goto("cbz %w0, %l1" :: "r"(x) :: l); return 1; l: return 0; }
N int mixed(int x) { void *p = &&l; if (x == 9) goto *p; asm goto("cbz %w0, %l1" :: "r"(x) :: l); return 1; l: return x; }
N int near(int x) /* TBZ reaches 32 KiB */
{
	volatile int v = 0;
	asm goto("tbz %w0, #0, %l1" :: "r"(x) :: far);
	return 1;
#define V v = v + 1; v = v + 1; v = v + 1; v = v + 1; v = v + 1; v = v + 1; v = v + 1; v = v + 1;
far:	V V V V
	return v;
}

/* operands of typeof and sizeof, initializers, and jumps into statements that nothing else reaches */
static inline int unused(int x) { asm goto("b %l0" :::: l); return 1; l: return 2; }
N int corners(int *arr1)
{
	int x = 0, sw = 2;
	__typeof__(({ asm goto("b %l0" :::: l); l: 1L; })) y = 5;
	int s = sizeof(({ __label__ q; asm goto("b %l0" :::: q); q: (char)1; }));
	switch (sw) { default: x = 1; asm goto("b %l0" :::: in); break; case 5: { if (0) { in: x += 2; } x += 4; } }
	do { asm goto("b %l0" :::: cont); x = 99; cont:; } while (x++ < 9);
	int arr[2] = { ({ int r; asm goto("mov %w0, #3\n\tb %l1" : "=r"(r) ::: k); r = 9; k: r; }), 4 };
	*arr1 = arr[0] * 10 + arr[1];
	asm goto("// %% %l[z]" :::: z);
z:	return sizeof y * 1000 + s * 100 + x;
}

int main(void)
{
	struct pair s = {0}; struct bits f = {0}; int v = 0, m = 1;
	printf("%d %d %d %d %d %d\n", cbz(0), cbz(3), cbnz(0), cbnz(1L << 40), tbnz(1L << 40), tbnz(~(1L << 40)));
	printf("%d %d %d %d %d %d\n", cond(1, 2), cond(2, 2), cond(3, 2), always(), nojump(), through());
	printf("%d %d %d\n", numbers(3, 4, 5), numbers(3, 0, 5), numbers(3, 4, -50));
	printf("%d %d %d %d\n", named(0), named(1), unmodified(0), unmodified(1));
	printf("%ld ", outputs(4, &v, &s, &f));
	printf("%ld ", outputs(5, &v, &s, &f));
	printf("%ld %d %d %d\n", outputs(6, &v, &s, &f), v, f.lo, f.hi);
	printf("%ld %ld %ld %ld\n", caller(0), caller(1), bound(-3), bound(4));
	printf("%d %d %d\n", loops(5), loops(1), retry(&m));
	printf("%d %d %d %d %d\n", only(0), only(1), macro(0, 1), macro(1, 0), macro(0, 0));
	printf("%d %d %d %d\n", type_name(0), type_name(2), inl(0), inl(1));
	printf("%ld\n", vla(100));
	printf("%d", cleanup(0)); printf(" %d", cleanup(1)); printf(" %d\n", cleanup(2));
	printf("%ld %ld %ld\n", temps(3), temps(4), temps(-7));
	printf("%d %d %d %d %d\n", table(0), table(1), table(2), section(0), section(4));
	printf("%d %d %d %d %d\n", mixed(0), mixed(1), mixed(9), near(0), near(1));
	printf("%d", corners(&v)); printf(" %d\n", v);
	return 0;
}
