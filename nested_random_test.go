package main

import (
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Random programs with nested functions, whose output is compared with that of
// gcc's programs: testdata/nested/random.out has it for the first seeds.
//
// Every function is given an int and returns one. It reads and writes its own
// variables and those of the functions around it, calls the functions that are
// visible, itself and the ones around it too, directly, through a pointer or as
// the comparison of a sort, and leaves by goto to a label further out. The
// arithmetic is unsigned or cannot overflow, no statement has two calls, and a
// counter ends the recursion.

type nestVar struct {
	name, kind string
	size       int // of an array
}

type nestFunc struct {
	name     string
	depth    int
	compares bool // int (const void *, const void *)
}

// randomScope is what is visible at some place.
type randomScope struct {
	vars   []nestVar
	funcs  []nestFunc
	labels []string
}

type nestProgram struct {
	r    *rand.Rand
	b    strings.Builder
	next int
	left int // functions to make
}

var nestScalars = []string{"signed char", "unsigned char", "short", "unsigned short", "int", "unsigned", "long",
	"unsigned long", "_Bool", "float", "double", "unsigned __int128"}

func (p *nestProgram) line(depth int, format string, args ...any) {
	p.b.WriteString(strings.Repeat("\t", depth))
	fmt.Fprintf(&p.b, format+"\n", args...)
}

func (p *nestProgram) name(prefix string) string {
	p.next++
	return fmt.Sprintf("%s%d", prefix, p.next)
}

func isRandomFloat(kind string) bool { return kind == "float" || kind == "double" }

// place returns a scalar lvalue in one of the variables, and its type.
func (p *nestProgram) place(s *randomScope) (string, string) {
	v := s.vars[p.r.Intn(len(s.vars))]
	switch v.kind {
	case "struct small":
		return v.name + "." + string("ab"[p.r.Intn(2)]), "int"
	case "struct big":
		if p.r.Intn(4) == 0 {
			return v.name + ".d", "double"
		}
		return fmt.Sprintf("%s.v[%d]", v.name, p.r.Intn(5)), "long"
	case "bits":
		return v.name + "." + []string{"lo", "mid", "hi"}[p.r.Intn(3)], "unsigned"
	case "complex":
		return "__real__ " + v.name, "double"
	case "vec":
		return fmt.Sprintf("%s[%d]", v.name, p.r.Intn(4)), "unsigned"
	case "array", "vla":
		if p.r.Intn(2) == 0 {
			return fmt.Sprintf("%s[%s]", v.name, p.index(s, v.size)), "unsigned"
		}
		return fmt.Sprintf("%s[%d]", v.name, p.r.Intn(v.size)), "unsigned"
	}
	return v.name, v.kind
}

func (p *nestProgram) index(s *randomScope, size int) string {
	for range 5 {
		if v := s.vars[p.r.Intn(len(s.vars))]; v.kind == "int" || v.kind == "unsigned" || v.kind == "long" {
			return fmt.Sprintf("(unsigned)%s %% %d", v.name, size)
		}
	}
	return fmt.Sprint(p.r.Intn(size))
}

// value is an unsigned expression, real one of type double that stays small.
func (p *nestProgram) value(s *randomScope, deep int) string {
	if deep == 0 || p.r.Intn(4) == 0 {
		for range 4 {
			if at, kind := p.place(s); !isRandomFloat(kind) {
				return "(unsigned)" + at
			}
		}
		return fmt.Sprintf("%du", p.r.Intn(1000))
	}
	a, b := p.value(s, deep-1), p.value(s, deep-1)
	switch p.r.Intn(8) {
	case 0:
		return fmt.Sprintf("(%s ? %s : %s)", a, b, p.value(s, deep-1))
	case 1:
		return fmt.Sprintf("(%s < %s)", a, b)
	case 2:
		return fmt.Sprintf("(%s %% %d)", a, 2+p.r.Intn(90))
	case 3:
		return fmt.Sprintf("({ unsigned t = %s; t ^ %s; })", a, b)
	}
	return fmt.Sprintf("(%s %s %s)", a, []string{"+", "-", "*", "^", "|", "&"}[p.r.Intn(6)], b)
}

func (p *nestProgram) real(s *randomScope) string {
	for range 4 {
		if at, kind := p.place(s); isRandomFloat(kind) {
			return fmt.Sprintf("%s * %g + %d", at, []float64{0.5, 0.25, -0.75}[p.r.Intn(3)], p.r.Intn(100))
		}
	}
	return fmt.Sprintf("(double)(%s)", p.value(s, 1))
}

func (p *nestProgram) assign(d int, s *randomScope) {
	at, kind := p.place(s)
	switch {
	case isRandomFloat(kind):
		p.line(d, "%s = %s;", at, p.real(s))
	case kind == "_Bool" || p.r.Intn(2) == 0:
		p.line(d, "%s = %s;", at, p.value(s, 2))
	case kind == "unsigned __int128" && p.r.Intn(2) == 0:
		p.line(d, "%s = %s * %s + ((unsigned __int128)%s << 77);", at, at, at, p.value(s, 1))
	case kind == "unsigned" || strings.HasPrefix(kind, "unsigned "):
		p.line(d, "%s %s= %s;", at, []string{"+", "-", "^", "|"}[p.r.Intn(4)], p.value(s, 1))
	default:
		p.line(d, "%s ^= %s;", at, p.value(s, 1))
	}
}

// call calls a visible function; the result goes to a variable.
func (p *nestProgram) call(d int, s *randomScope) {
	f := s.funcs[p.r.Intn(len(s.funcs))]
	if f.compares {
		for range 4 {
			if v := s.vars[p.r.Intn(len(s.vars))]; v.kind == "array" || v.kind == "vla" {
				p.line(d, "sort(%s, %d, %s);", v.name, v.size, f.name)
				return
			}
		}
		p.line(d, "{ unsigned t[5] = { 5, %s, 3, 9, 1 }; sort(t, 5, %s); mix(t[1]); }", p.value(s, 1), f.name)
		return
	}
	arg := p.value(s, 1)
	var call string
	switch p.r.Intn(5) {
	case 0:
		call = fmt.Sprintf("pass(%s, %s)", f.name, arg)
	case 1:
		call = fmt.Sprintf("many(1, %s, 2.5, 3, 4, 5, 6, 7, 8, 9, &%s)", arg, f.name)
	case 2:
		p.line(d, "{ int (*fp)(int) = %s; mix(fp(%s)); }", f.name, arg)
		return
	default:
		call = fmt.Sprintf("%s(%s)", f.name, arg)
	}
	if at, kind := p.place(s); p.r.Intn(2) == 0 && !isRandomFloat(kind) && !strings.Contains(at, "%") {
		p.line(d, "%s = %s;", at, call)
	} else {
		p.line(d, "mix(%s);", call)
	}
}

func (p *nestProgram) declare(d int, s *randomScope) {
	v := nestVar{name: p.name("v")}
	storage := ""
	if p.r.Intn(6) == 0 {
		storage = "register "
	}
	switch p.r.Intn(12) {
	case 0:
		v.kind = "struct small"
		p.line(d, "%sstruct small %s = { %d, %d };", storage, v.name, p.r.Intn(100), p.r.Intn(100))
	case 1:
		v.kind = "struct big"
		p.line(d, "struct big %s = { { %d, 2, %d }, 1.5 };", v.name, p.r.Intn(100), p.r.Intn(100))
	case 2:
		v.kind, v.size = "array", 3+p.r.Intn(9)
		p.line(d, "unsigned %s[%d] = { %d, %d, 5 };", v.name, v.size, p.r.Intn(100), p.r.Intn(100))
	case 3, 4:
		v.kind, v.size = "vla", 3+p.r.Intn(9)
		n := p.name("n")
		p.line(d, "int %s = %d; unsigned %s[%s]; for (int i = 0; i < %s; i++) %s[i] = i * %d;", n, v.size, v.name, n, n, v.name, p.r.Intn(50))
	case 5:
		v.kind = "bits"
		p.line(d, "struct { unsigned lo : 5, mid : 17; unsigned long hi : 40; } %s = { 3, %d, 9 };", v.name, p.r.Intn(1000))
	case 6:
		v.kind = "complex"
		p.line(d, "_Complex double %s = %d + 2.0i;", v.name, p.r.Intn(9))
	case 7:
		v.kind = "vec"
		p.line(d, "vec %s = { 1, %d, 3, 4 };", v.name, p.r.Intn(1000))
	default:
		v.kind = nestScalars[p.r.Intn(len(nestScalars))]
		p.line(d, "%s%s %s = %d;", storage, v.kind, v.name, p.r.Intn(100))
	}
	s.vars = append(s.vars, v)
}

// show folds the variables of a scope into the checksum.
func (p *nestProgram) show(d int, vars []nestVar) {
	for _, v := range vars {
		switch v.kind {
		case "struct small":
			p.line(d, "mix(%s.a); mix(%s.b);", v.name, v.name)
		case "struct big":
			p.line(d, "for (int i = 0; i < 5; i++) mix(%s.v[i]); real(%s.d);", v.name, v.name)
		case "bits":
			p.line(d, "mix(%s.lo); mix(%s.mid); mix(%s.hi);", v.name, v.name, v.name)
		case "complex":
			p.line(d, "real(__real__ %s); real(__imag__ %s);", v.name, v.name)
		case "vec":
			p.line(d, "for (int i = 0; i < 4; i++) mix(%s[i]);", v.name)
		case "array", "vla":
			p.line(d, "for (int i = 0; i < %d; i++) mix(%s[i]);", v.size, v.name)
		case "float", "double":
			p.line(d, "real(%s);", v.name)
		case "unsigned __int128":
			p.line(d, "mix(%s); mix(%s >> 64);", v.name, v.name)
		default:
			p.line(d, "mix(%s);", v.name)
		}
	}
}

// statements makes n statements in the scope s, which is the caller's own copy.
func (p *nestProgram) statements(d, depth, n int, s *randomScope) {
	first := len(s.vars)
	for range 1 + p.r.Intn(3) {
		p.declare(d, s)
	}
	for ; n > 0; n-- {
		switch kind := p.r.Intn(12); {
		case kind < 3 && p.left > 0 && depth < 5:
			p.function(d, depth+1, s)
		case kind < 5:
			p.call(d, s)
		case kind < 6 && len(s.labels) > 0:
			p.line(d, "if (%s %% 5 == 0) goto %s;", p.value(s, 2), s.labels[p.r.Intn(len(s.labels))])
		case kind < 8 && d < 9:
			inner := s.clone()
			label := p.name("L")
			switch p.r.Intn(3) {
			case 0:
				p.line(d, "for (int i = 0; i < %d; i++) {", 1+p.r.Intn(4))
			case 1:
				p.line(d, "if (%s & 3) {", p.value(s, 1))
			default:
				p.line(d, "{")
			}
			p.line(d+1, "__label__ %s;", label)
			inner.labels = append(inner.labels, label)
			p.line(d+1, "{") // no array begins between a goto and the label
			p.statements(d+2, depth, 1+p.r.Intn(5), inner)
			p.line(d+1, "}")
			p.line(d, "%s: ;", label)
			p.line(d, "}")
		case kind < 9:
			p.declare(d, s)
		default:
			p.assign(d, s)
		}
	}
	p.show(d, s.vars[first:])
}

func (s *randomScope) clone() *randomScope {
	return &randomScope{append([]nestVar(nil), s.vars...), append([]nestFunc(nil), s.funcs...), append([]string(nil), s.labels...)}
}

// function defines a function in the scope s, or in the file if depth is 0.
func (p *nestProgram) function(d, depth int, s *randomScope) {
	p.left--
	f := nestFunc{name: p.name("f"), depth: depth}
	inner := s.clone()
	if depth > 0 && p.r.Intn(6) == 0 {
		f.compares = true
		p.line(d, "int %s(const void *x, const void *y) {", f.name)
		for range p.r.Intn(3) {
			p.assign(d+1, s)
		}
		if len(s.labels) > 0 && p.r.Intn(3) == 0 {
			p.line(d+1, "if (*(unsigned *)x %% 7 == 3) goto %s;", s.labels[p.r.Intn(len(s.labels))])
		}
		p.line(d+1, "unsigned a = *(unsigned *)x, b = *(unsigned *)y;")
		p.line(d+1, "return a < b ? -1 : a > b;")
		p.line(d, "}")
		s.funcs = append(s.funcs, f)
		return
	}
	arg := p.name("a")
	storage := ""
	if depth == 0 {
		storage = "static "
	} else if p.r.Intn(4) == 0 {
		p.line(d, "auto int %s(int);", f.name)
	}
	p.line(d, "%sint %s(int %s) {", storage, f.name, arg)
	p.line(d+1, "if (budget-- <= 0) return %s;", arg)
	inner.vars = append(inner.vars, nestVar{name: arg, kind: "int"})
	inner.funcs = append(inner.funcs, f)
	p.statements(d+1, depth, 3+p.r.Intn(8), inner)
	p.line(d+1, "return %s;", p.value(inner, 2))
	p.line(d, "}")
	s.funcs = append(s.funcs, f)
}

const nestedProlog = `#include <stdio.h>
#include <string.h>
struct small { int a, b; };
struct big { long v[5]; double d; };
typedef unsigned vec __attribute__((vector_size(16)));
static unsigned long sum;
static int budget;
static void mix(unsigned long v) { sum = (sum ^ v) * 1099511628211u; sum ^= sum >> 29; }
static void real(double d) { unsigned long v; memcpy(&v, &d, 8); mix(d == d ? v : 1); }
static __attribute__((noinline)) int pass(int (*f)(int), int k) {
	register long a = sum, b = sum * 3;
	int r = f(k);
	return r + (a * 3 == b);
}
static __attribute__((noinline)) int many(int a, int b, double c, int d, int e, int f, int g, int h, int i, int j, int (*fn)(int)) {
	return fn(b) + a + (int)c + d + e + f + g + h + i + j;
}
static __attribute__((noinline)) void sort(unsigned *v, int n, int (*cmp)(const void *, const void *)) {
	for (int i = 1; i < n; i++)
		for (int j = i; j > 0 && cmp(&v[j - 1], &v[j]) > 0; j--) { unsigned t = v[j]; v[j] = v[j - 1]; v[j - 1] = t; }
}
`

func randomNested(seed int64) string {
	p := &nestProgram{r: rand.New(rand.NewSource(seed))}
	p.b.WriteString(nestedProlog)
	file := &randomScope{}
	for range 2 + p.r.Intn(2) {
		v := nestVar{name: p.name("g"), kind: nestScalars[p.r.Intn(len(nestScalars))]}
		p.line(0, "static %s %s = %d;", v.kind, v.name, p.r.Intn(100))
		file.vars = append(file.vars, v)
	}
	for range 3 {
		p.left = 4 + p.r.Intn(9)
		p.function(0, 0, file)
	}
	p.line(0, "int main(void) {")
	for _, f := range file.funcs {
		for k := range 3 {
			p.line(1, `budget = 400; mix(%s(%d)); printf("%%lx\n", sum);`, f.name, k*7)
		}
	}
	p.show(1, file.vars)
	p.line(1, `printf("%%lx\n", sum);`)
	p.line(0, "\treturn 0;\n}")
	return p.b.String()
}

// TestNestedRandom compares the first programs with random.out. With
// GASTON_NESTED_SEEDS=from-to it compares those with gcc -O0 and -O2 instead.
func TestNestedRandom(t *testing.T) {
	requireProgRunner(t)
	const file = "testdata/nested/random.out"
	var from, to int64 = 0, 40
	seeds := os.Getenv("GASTON_NESTED_SEEDS")
	if seeds != "" {
		if _, err := fmt.Sscanf(seeds, "%d-%d", &from, &to); err != nil {
			t.Fatal(err)
		}
	}
	if os.Getenv("GASTON_NESTED_UPDATE") != "" { // with gcc's output
		var all []string
		for seed := from; seed < to; seed++ {
			src := filepath.Join(t.TempDir(), "r.c")
			if err := os.WriteFile(src, []byte(randomNested(seed)), 0o644); err != nil {
				t.Fatal(err)
			}
			all = append(all, refOutput(t, []string{src}, "-ffp-contract=off"))
		}
		if err := os.WriteFile(file, []byte(strings.Join(all, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(string(data), "\n\n")
	if seeds == "" && len(want) != int(to) {
		t.Fatalf("%s has %d outputs", file, len(want))
	}
	lib := buildLibgastonc(t)
	dir := t.TempDir()
	var wait sync.WaitGroup
	var compiling sync.Mutex // the compiler's options are global
	slots := make(chan bool, 4)
	for seed := from; seed < to; seed++ {
		wait.Go(func() {
			slots <- true
			defer func() { <-slots }()
			base := filepath.Join(dir, fmt.Sprint(seed))
			if keep := os.Getenv("GASTON_NESTED_KEEP"); keep != "" {
				os.WriteFile(filepath.Join(keep, fmt.Sprintf("%d.c", seed)), []byte(randomNested(seed)), 0o644)
			}
			if err := os.WriteFile(base+".c", []byte(randomNested(seed)), 0o644); err != nil {
				t.Error(err)
				return
			}
			compiling.Lock()
			err := compileObjPath(base+".c", base+".o", nil)
			if err == nil {
				err = linkWithOptions(base, nil, []string{base + ".o", lib}, linkOptions{noStackWarning: true})
			}
			compiling.Unlock()
			if err != nil {
				t.Errorf("seed %d: %v", seed, err)
				return
			}
			got, err := progCmd(base).Output()
			for range 20 { // another test's child may still have the file open for writing
				if !errors.Is(err, syscall.ETXTBSY) {
					break
				}
				time.Sleep(20 * time.Millisecond)
				got, err = progCmd(base).Output()
			}
			if err != nil {
				t.Errorf("seed %d: %v", seed, err)
			}
			if seeds == "" && strings.TrimSpace(string(got)) != strings.TrimSpace(want[seed]) {
				t.Errorf("seed %d: %s", seed, firstDifference(string(got), want[seed]))
			}
			if seeds == "" && !checkGcc() {
				return
			}
			for _, level := range []string{"-O0", "-O2"} {
				ref := base + level
				if out, err := exec.Command("gcc", "-w", level, "-ffp-contract=off", "-o", ref, base+".c").CombinedOutput(); err != nil {
					t.Errorf("seed %d: gcc %s: %v\n%s", seed, level, err, out)
					continue
				}
				out, err := exec.Command(ref).Output()
				if again, _ := exec.Command(ref).Output(); string(again) != string(out) {
					t.Logf("seed %d: the program of gcc %s prints something else each time", seed, level) // 36, by its scalar replacement
					continue
				}
				if err != nil || string(out) != string(got) {
					t.Errorf("seed %d: gcc %s: %v %s", seed, level, err, firstDifference(string(got), string(out)))
				}
			}
		})
	}
	wait.Wait()
}
