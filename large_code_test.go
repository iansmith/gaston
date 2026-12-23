package main

import (
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The large-program tests: code, frames, objects and jumps beyond what one
// instruction reaches. The programs are generated, since their size is their
// point, and each prints what the same source compiled by gcc prints.

// largeManyFuncs is more than 1 MiB of functions with the uses of addresses
// behind them: a string literal, a variable, a function and a constant.
func largeManyFuncs() string {
	var b strings.Builder
	b.WriteString("#include <stdio.h>\n" +
		"int first = 11;\n" +
		"static int hidden = 5;\n" +
		"#define F(n) int f##n(int *p) { int i, s = 0; for (i = 0; i < 9; i++) " +
		"{ s += p[i] * i + p[i+1] / (i+1); p[i] ^= s; } return s; }\n")
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&b, "F(%d)\n", i)
	}
	b.WriteString(`static const char *name(void) { return "hello"; }
int last = 22;
static double scale(double x) { return x * 1.5 + 0.1; }
static float half(float x) { return x * 0.5f; }
int main(void) {
	int v[10] = {3, 1, 4, 1, 5, 9, 2, 6, 5, 3};
	int (*fp)(int *) = f2999;
	puts(name());
	printf("%d %d %d\n", f0(v), f1500(v), fp(v));
	printf("%d %d %d %g %g\n", first, last, hidden, scale(2.0), (double)half(3.0f));
	first += last; hidden *= 3;
	printf("%d %d %d\n", first, hidden, fp == f2999);
	return 0;
}
`)
	return b.String()
}

// largeOneFunc is one function of more than 1 MiB whose loop, the if around
// it, a do-while and a computed goto all span the body.
func largeOneFunc() string {
	var b strings.Builder
	b.WriteString(`#include <stdio.h>
unsigned long big(int n, int *p) {
	unsigned long s = 0;
	int i, rounds = 0;
	void *out = &&done;
	if (n > 0) {
		for (i = 0; i < n; i++) {
`)
	for k := 0; k < 9000; k++ {
		fmt.Fprintf(&b, "\t\t\ts += p[%d] + (s << %d) + i;\n", k&7, 1+k%3)
	}
	b.WriteString(`		}
		do {
			rounds++;
`)
	for k := 0; k < 9000; k++ {
		fmt.Fprintf(&b, "\t\t\ts += p[%d] - (s >> %d);\n", k&7, 1+k%5)
	}
	b.WriteString(`		} while (rounds < 2);
		if (n == 3)
			goto *out;
		s ^= 0x5555;
	} else {
		s = -1;
	}
	s += 1000000007;
done:
	return s + rounds;
}
int main(void) {
	int v[8] = {3, 1, 4, 1, 5, 9, 2, 6};
	printf("%lu %lu %lu %lu\n", big(0, v), big(1, v), big(3, v), big(7, v));
	return 0;
}
`)
	return b.String()
}

// largeFrames has frames above 4 KiB, 32 KiB and 1 MiB, with variables on both
// sides of the large one, stack arguments above it and a va_list.
const largeFrames = `#include <stdio.h>
#include <stdarg.h>
static void fill(unsigned char *p, long n, int seed) {
	long i;
	for (i = 0; i < n; i++)
		p[i] = (unsigned char)(i * 7 + seed);
}
static long sum(const unsigned char *p, long n) {
	long i, s = 0;
	for (i = 0; i < n; i++)
		s += p[i] * (i % 13 + 1);
	return s;
}
struct pair { long a, b; };
#define FRAME(name, size) \
long name(int depth, long a1, long a2, long a3, long a4, long a5, long a6, long a7, \
          long s1, struct pair s2, double d1, long s3) { \
	long before = a1 + s1; \
	int small1[3] = {1, 2, 3}; \
	unsigned char buf[size]; \
	long after = s3 - a7; \
	double fd = d1 * 2; \
	short small2[5] = {5, 4, 3, 2, 1}; \
	long r; \
	fill(buf, sizeof buf, depth); \
	buf[0] ^= 0x5a; buf[sizeof buf - 1] ^= 0xa5; buf[sizeof buf / 2] += 3; \
	r = sum(buf, sizeof buf) + before * 3 + after * 5 + small1[2] + small2[4] + s2.a - s2.b + (long)fd; \
	if (depth > 0) \
		r += name(depth - 1, a2, a3, a4, a5, a6, a7, a1, s3, s2, d1 + 1, s1) / 3; \
	before++; after--; \
	return r + before + after + small1[0] + small2[0] + buf[sizeof buf - 2] + a2 + a3 + a4 + a5 + a6; \
}
FRAME(f5k, 5000)
FRAME(f40k, 40000)
FRAME(f1m, 1 << 20)
FRAME(f3m, 3 << 20)
static long vsum(int n, ...) {
	long before = 7;
	unsigned char buf[1 << 20];
	long after = 9, s = 0;
	va_list ap;
	int i;
	fill(buf, sizeof buf, n);
	va_start(ap, n);
	for (i = 0; i < n; i++)
		s += (i & 1) ? (long)va_arg(ap, double) : va_arg(ap, long);
	va_end(ap);
	return s + before + after + buf[sizeof buf - 1] + buf[70000];
}
int main(void) {
	struct pair p = {1000, 1};
	printf("%ld\n", f5k(2, 1, 2, 3, 4, 5, 6, 7, 8, p, 1.5, 9));
	printf("%ld\n", f40k(2, 1, 2, 3, 4, 5, 6, 7, 8, p, 2.5, 9));
	printf("%ld\n", f1m(2, 1, 2, 3, 4, 5, 6, 7, 8, p, 3.5, 9));
	printf("%ld\n", f3m(1, 1, 2, 3, 4, 5, 6, 7, 8, p, 4.5, 9));
	printf("%ld\n", vsum(12, 1L, 2.0, 3L, 4.0, 5L, 6.0, 7L, 8.0, 9L, 10.0, 11L, 12.0));
	return 0;
}
`

// largeSwitch is a dense switch of 70,000 cases. gcc 13 needs a minute to
// compile it, so its output is kept here and compared with gcc's only when
// GASTON_CHECK_GCC is set.
const largeSwitchWant = "13 7932 48781 5465 -1 -1 3191452994\n"

func largeSwitch() string {
	var b strings.Builder
	b.WriteString("#include <stdio.h>\nint pick(int x) {\n\tint r;\n\tswitch (x) {\n")
	for i := 0; i < 70000; i++ {
		fmt.Fprintf(&b, "\tcase %d: r = %d; break;\n", i, (i*7919+13)%100003)
	}
	b.WriteString(`	default: r = -1; break;
	}
	return r;
}
int main(void) {
	int x;
	unsigned s = 0;
	for (x = -3; x < 70003; x += 53)
		s = s * 31 + pick(x);
	printf("%d %d %d %d %d %d %u\n", pick(0), pick(1), pick(34999), pick(69999), pick(70000), pick(-1), s);
	return 0;
}
`)
	return b.String()
}

// largeObjects has members and elements at offsets above 32 KiB and 16 MiB,
// reached through a variable, a pointer and a constant index.
const largeObjects = `#include <stdio.h>
#include <stdlib.h>
struct big {
	char c;
	char pad1[40000];
	int m1;
	short h1;
	unsigned bits1 : 5;
	char pad2[17000000];
	long m2;
	double d2;
	unsigned char b2;
	int bits2 : 7;
	struct { short x; long y; } in;
	char pad3[70000];
	float f3;
};
static struct big g;
static long table[3000000];
static void set(struct big *p, int k) {
	p->c = k; p->m1 = k * 3; p->h1 = -k; p->bits1 = k + 1;
	p->m2 = k * 1000003L; p->d2 = k / 4.0; p->b2 = 200 + k; p->bits2 = -k;
	p->in.x = k * 5; p->in.y = -k * 7L; p->f3 = k * 0.5f;
	p->pad1[39999] = k + 1; p->pad2[16999999] = k + 2; p->pad3[69999] = k + 3;
}
static void show(const struct big *p) {
	printf("%d %d %d %u %ld %g %d %d %d %ld %g %d %d %d\n", p->c, p->m1, p->h1, p->bits1,
		p->m2, p->d2, p->b2, p->bits2, p->in.x, p->in.y, (double)p->f3,
		p->pad1[39999], p->pad2[16999999], p->pad3[69999]);
}
int main(void) {
	struct big *h = calloc(1, sizeof *h);
	long *t = table;
	set(&g, 3);
	set(h, 9);
	g.m2 += h->m2; g.bits1 += 2; h->in.y -= g.in.x;
	show(&g);
	show(h);
	table[5000] = 1; table[2999999] = 2; t[2500000] = 3;
	printf("%ld %ld %ld %ld\n", t[5000], table[2500000], t[2999999], (long)sizeof g);
	printf("%ld %ld\n", (long)((char *)&g.m2 - (char *)&g), (long)((char *)&h->f3 - (char *)h));
	return 0;
}
`

func TestLargePrograms(t *testing.T) {
	requireInterop(t)
	libPath := buildLibgastonc(t)
	for _, tt := range []struct {
		name string
		src  string
		// The sizes in bytes that .text and one of its functions must exceed.
		minText, minFunc uint64
		// want, if not "", is the output of gcc's program.
		want string
	}{
		{"many_functions", largeManyFuncs(), 1 << 20, 0, ""},
		{"one_function", largeOneFunc(), 0, 1 << 20, ""},
		{"frames", largeFrames, 0, 0, ""},
		{"switch", largeSwitch(), 0, 1 << 20, largeSwitchWant},
		{"objects", largeObjects, 0, 0, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			src, obj, bin, ref := filepath.Join(dir, "p.c"), filepath.Join(dir, "p.o"), filepath.Join(dir, "p"), filepath.Join(dir, "ref")
			if err := os.WriteFile(src, []byte(tt.src), 0o644); err != nil {
				t.Fatal(err)
			}
			want := tt.want
			if want == "" || os.Getenv("GASTON_CHECK_GCC") != "" {
				if out, err := exec.Command("gcc", "-O0", "-w", "-o", ref, src).CombinedOutput(); err != nil {
					t.Fatalf("gcc: %v\n%s", err, out)
				}
				want = runOutput(t, ref)
				if tt.want != "" && want != tt.want {
					t.Fatalf("gcc's program prints %q, the test expects %q", want, tt.want)
				}
			}
			if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
				t.Fatal(err)
			}
			text, largest := textSizes(t, obj)
			if text < tt.minText || largest < tt.minFunc {
				t.Fatalf(".text has %d bytes and its largest function %d: the test needs %d and %d", text, largest, tt.minText, tt.minFunc)
			}
			if err := link(bin, []string{obj, libPath}); err != nil {
				t.Fatal(err)
			}
			if got := runOutput(t, bin); got != want {
				t.Errorf("got:\n%swant:\n%s", got, want)
			}
		})
	}
}

// textSizes returns the size of .text in an object and the largest distance
// between two of its function symbols, or from the last one to its end.
func textSizes(t *testing.T, obj string) (text, largest uint64) {
	t.Helper()
	f, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	sec := f.Section(".text")
	text = sec.Size
	var starts []uint64
	for _, s := range syms {
		if elf.ST_TYPE(s.Info) == elf.STT_FUNC && int(s.Section) < len(f.Sections) && f.Sections[s.Section] == sec {
			starts = append(starts, s.Value)
		}
	}
	for _, a := range starts {
		next := text
		for _, b := range starts {
			if b > a && b < next {
				next = b
			}
		}
		largest = max(largest, next-a)
	}
	return text, largest
}
