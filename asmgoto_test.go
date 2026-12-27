package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// buildRunAsm compiles src with the options for gaston, links it with gcc and
// runs it.
func buildRunAsm(t *testing.T, src string, gaston, gcc []string) string {
	t.Helper()
	dir := t.TempDir()
	obj, bin := filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
	if r := runIn(t, ".", driverBin(t), append(gaston, "-c", "-o", obj, src)...); r.status != 0 {
		t.Fatalf("%v: %s", gaston, r.stderr)
	}
	if r := runIn(t, ".", "gcc", append(gcc, "-o", bin, obj)...); r.status != 0 {
		t.Fatalf("link: %s", r.stderr)
	}
	return runOutput(t, bin)
}

// TestAsmGotoPIC: the jumps, and the labels in data, are right in code for
// any address, linked as a position-independent executable.
func TestAsmGotoPIC(t *testing.T) {
	requireInterop(t)
	for _, name := range []string{"goto", "empty"} {
		want, err := os.ReadFile("testdata/asm/" + name + ".out")
		if err != nil {
			t.Fatal(err)
		}
		if got := buildRunAsm(t, "testdata/asm/"+name+".c", []string{"-fPIC"}, []string{"-pie"}); got != string(want) {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, want)
		}
	}
}

// TestAsmGotoReleasesArrays: a jump out of the scope of a variable length
// array releases it, so that a loop made of such jumps runs in constant
// stack. gcc does not at -O0: there the program ends with a stack overflow.
func TestAsmGotoReleasesArrays(t *testing.T) {
	requireInterop(t)
	src := filepath.Join(t.TempDir(), "a.c")
	const program = `#include <stdio.h>
int main(void)
{
	int k = 0, n = 5000;
again:
	if (k++ < 100000) {
		volatile char v[n];
		v[0] = v[n - 1] = k;
		{
			volatile long w[n];
			w[n - 1] = k;
			asm goto("tbnz %w0, #0, %l1" :: "r"(k) :: again);
		}
		asm goto("b %l0" :::: again);
	}
	printf("%d\n", k);
	return 0;
}
`
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := buildRunAsm(t, src, nil, nil); got != "100001\n" {
		t.Errorf("got %q", got)
	}
}

// TestAsmGotoFlow: what follows an asm goto and its labels are both reached.
func TestAsmGotoFlow(t *testing.T) {
	const warning = "'noreturn' function does return"
	for _, tt := range []struct {
		src     string
		returns bool
	}{
		{`void die(void) __attribute__((noreturn)); __attribute__((noreturn)) void f(int x) { asm goto("cbz %w0, %l1" :: "r"(x) :: l); die(); l:; }`, true},
		{`void die(void) __attribute__((noreturn)); __attribute__((noreturn)) void f(int x) { asm goto("cbz %w0, %l1" :: "r"(x) :: l); for (;;); l: die(); }`, false},
		{`void die(void) __attribute__((noreturn)); __attribute__((noreturn)) void f(int x) { asm goto("b %l0" :::: l); return; l: die(); }`, true},
		{`void die(void) __attribute__((noreturn)); __attribute__((noreturn)) void f(int x) { l: asm goto("b %l0" :::: l); die(); }`, false},
	} {
		dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
		if r := runIn(t, dir, driverBin(t), "-c", "a.c"); r.status != 0 || strings.Contains(r.stderr, warning) != tt.returns {
			t.Errorf("%s\n\texit %d, %q", tt.src, r.status, r.stderr)
		}
		if checkGcc() {
			if r := runIn(t, dir, "gcc", "-c", "-o", "g.o", "a.c"); r.status != 0 || strings.Contains(r.stderr, warning) != tt.returns && !strings.Contains(r.stderr, "does return") {
				t.Errorf("gcc: %s\n\texit %d, %q", tt.src, r.status, r.stderr)
			}
		}
	}
}

// TestAsmGotoAtFileScope: only a statement can jump.
func TestAsmGotoAtFileScope(t *testing.T) {
	dir := tree(t, map[string]string{"a.c": "int x;\nasm goto(\"nop\");\n"})
	if r := runIn(t, dir, driverBin(t), "-c", "a.c"); r.status == 0 || !strings.HasPrefix(r.stderr, "a.c:2: asm goto outside of a function") {
		t.Errorf("exit %d, %q", r.status, r.stderr)
	}
	if checkGcc() {
		if r := runIn(t, dir, "gcc", "-c", "a.c"); r.status == 0 {
			t.Error("gcc accepts it")
		}
	}
}

// TestAsmGotoLives: a temporary that is read behind a label is needed up to
// the asm that jumps back there, also where the asm is not the last quad of
// what would be one block without its labels.
func TestAsmGotoLives(t *testing.T) {
	temp := func(name string) IRAddr { return IRAddr{Kind: AddrTemp, Name: name} }
	fn := &IRFunc{Quads: []Quad{
		{Op: IRCopy, Dst: temp("#t0"), Src1: constAddr(1)},
		{Op: IRLabel, Extra: "L0"},
		{Op: IRParam, Src1: temp("#t0")},
		{Op: IRCall, Dst: temp("#t1"), Extra: "f"},
		{Op: IRParam, Src1: temp("#t1")},
		{Op: IRCall, Dst: temp("#t2"), Extra: "f"},
		{Op: IRAsm, Src2: constAddr(1), Extra: "L1 L0"},
		{Op: IRLabel, Extra: "L1"},
		{Op: IRReturn},
	}}
	// The same with the way on before the label.
	inBlock := &IRFunc{Quads: append(append([]Quad(nil), fn.Quads[:7]...),
		Quad{Op: IRCopy, Dst: temp("#t3"), Src1: constAddr(2)}, Quad{Op: IRReturn, Src1: temp("#t3")}, fn.Quads[7], fn.Quads[8])}
	for i, fn := range []*IRFunc{fn, inBlock} {
		for _, l := range tempLives(fn) {
			if l.name == "#t0" && (l.from != 0 || l.to != 6) {
				t.Errorf("%d: #t0 is needed from %d to %d, want 0 to 6", i, l.from, l.to)
			}
		}
	}
}

// TestAsmUniqueNumber: "%=" is a number of its own in every asm
// statement, the same wherever it stands in one.
func TestAsmUniqueNumber(t *testing.T) {
	requireInterop(t)
	src := filepath.Join(t.TempDir(), "a.c")
	const program = `#include <stdio.h>
#define ABS(x) ({ long r_ = (x); asm("cmp %0, #0\n\tb.ge .Lpositive%=\n\tneg %0, %0\n.Lpositive%=:" : "+r"(r_) :: "cc"); r_; })
#define NOT_ZERO(x) ({ __label__ zero; int r_ = 0; asm goto("cbnz %0, .Lskip%=\n\tb %l1\n.Lskip%=:" :: "r"((long)(x)) :: zero); r_ = 1; zero: r_; })
static long sum(long *p)
{
	long r;
	asm("ld1 {v0.2d}, [%1] // %=|%%\n\taddp d0, v0.2d\n\tfmov %0, d0" : "=r"(r) : "r"(p) : "v0", "memory");
	return r;
}
int main(void)
{
	long v[2] = {40, 2};
	printf("%ld %ld %ld %d %d %ld\n", ABS(-3L), ABS(4L), ABS(ABS(-5L) - 9), NOT_ZERO(0), NOT_ZERO(7), sum(v));
	return 0;
}
`
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	const want = "3 4 4 0 1 42\n"
	if got := buildRunAsm(t, src, nil, nil); got != want {
		t.Errorf("got %q", got)
	}
	if checkGcc() {
		if got := gccOutput(t, src); got != want {
			t.Errorf("gcc: %q", got)
		}
	}
	dir := tree(t, map[string]string{"a.c": "void f(void) { asm(\"nop%=\" ::); }\n"})
	if r := runIn(t, dir, driverBin(t), "-c", "a.c"); r.status == 0 || !strings.Contains(r.stderr, "(line 1, column 1 of the template)") {
		t.Errorf("exit %d, %q", r.status, r.stderr)
	}
}

// TestAsmGotoNested: asm goto in a nested function, and in one that has them,
// to labels of its own and of the enclosing function. gcc 13 compiles outward
// without the jump.
func TestAsmGotoNested(t *testing.T) {
	requireInterop(t)
	src := filepath.Join(t.TempDir(), "a.c")
	const program = `#include <stdio.h>
#define N __attribute__((noinline))
N int outward(int x)
{
	__label__ out;
	long got = 5;
	char v[x + 1];
	int in(int y)
	{
		long w[y + 1];
		w[y] = y;
		asm goto("mov %0, #7\n\tcbz %w1, %l2" : "=&r"(got) : "r"(y) :: out);
		return w[y];
	}
	v[x] = 1;
	return in(x) + 10 * v[x];
out:	return 100 + got;
}
N int both(int n)
{
	__label__ far;
	int sum = 0;
	int in(int y)
	{
		int t = 0;
	again:
		t++;
		asm goto("cmp %w0, %w1\n\tb.lt %l2" :: "r"(t), "r"(y) : "cc" : again);
		register long k asm("x18") = t;
		asm("add %0, %0, #1" : "+r"(k));
		if (k > 50)
			goto far;
		sum += k;
		return n + t;
	}
	int (*volatile p)(int) = in;
	for (int i = 0; i < 5; i++) {
		asm goto("tbnz %w0, #1, %l1" :: "r"(i) :: skip);
		sum += p(i * 3) * 100;
	skip:;
	}
	asm("" ::: "x18", "x19", "x20", "x21", "x22", "x23", "x24", "x25", "x26", "x27", "x28");
	{
		long w[n];
		w[0] = 7;
		asm goto("cbz %w0, %l1" :: "r"(n - 9) :: far);
		sum += in(n * 20) + w[0];
	}
far:	return sum + n;
}
int main(void)
{
#ifndef GCC
	printf("%d %d ", outward(0), outward(3));
#endif
	printf("%d %d %d\n", both(1), both(4), both(9));
	return 0;
}
`
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	const want = "1969 2823 4328\n"
	if got := buildRunAsm(t, src, nil, []string{"-w"}); got != "107 13 "+want {
		t.Errorf("got %q", got)
	}
	if checkGcc() {
		if got := gccOutput(t, src, "-DGCC", "-w"); got != want {
			t.Errorf("gcc: %q", got)
		}
	}
}
