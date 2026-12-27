package main

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Tests of variable length arrays as members of structures and unions
// (vmlayout.go, vmir.go, vmcheck.go) with the programs in testdata/vmstruct.

// TestRunTimeStructPrograms: testdata/vmstruct/<name>.c prints <name>.out, as
// the program of gcc 13 -O0 does.
func TestRunTimeStructPrograms(t *testing.T) {
	requireProgRunner(t)
	files, _ := filepath.Glob("testdata/vmstruct/*.c")
	if len(files) < 90 {
		t.Fatalf("%d programs", len(files))
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".c"), func(t *testing.T) {
			want, err := os.ReadFile(strings.TrimSuffix(file, ".c") + ".out")
			if err != nil {
				t.Fatal(err)
			}
			if got := gastonOutput(t, []string{file}); got != string(want) {
				t.Errorf("%s", firstDifference(got, string(want)))
			}
			if got := runOutput(t, linkMusl(t, compileForMusl(t, file))); got != string(want) {
				t.Errorf("musl: %s", firstDifference(got, string(want)))
			}
			if checkGcc() {
				if got := refOutput(t, []string{file}); got != string(want) {
					t.Errorf("gcc: %s", firstDifference(got, string(want)))
				}
			}
		})
	}
}

// runTimeForm is a program of one line and the message it gets, "" for none.
type runTimeForm struct{ src, want string }

func readForms(t *testing.T, name string) (forms []runTimeForm) {
	t.Helper()
	data, err := os.ReadFile("testdata/vmstruct/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	want := ""
	for _, line := range strings.Split(string(data), "\n") {
		if message, ok := strings.CutPrefix(line, "= "); ok {
			want = message
		} else if line != "" && line[0] != '#' {
			forms = append(forms, runTimeForm{line, want})
		}
	}
	return forms
}

// TestRunTimeStructForms: what is accepted, and the message for everything
// that is not. gcc refuses the programs of refused.txt and accepts those of
// accepted.txt; the other two lists are the known differences.
func TestRunTimeStructForms(t *testing.T) {
	for _, list := range []struct {
		name string
		gcc  string // the statuses that gcc may have: it ends with 1 on an error, with 4 or 1 on its own failure
	}{{"accepted", "0"}, {"refused", "1"}, {"unsupported", "014"}, {"gccfails", "14"}} {
		forms := readForms(t, list.name)
		if len(forms) == 0 {
			t.Fatalf("no programs in %s", list.name)
		}
		for _, form := range forms {
			if got, _ := compileWarnings(t, form.src+"\n"); form.want == "" && got != "" || !strings.Contains(got, form.want) {
				t.Errorf("%s: %s\n\tgot  %q\n\twant %q", list.name, form.src, got, form.want)
			}
		}
		if !checkGcc() {
			continue
		}
		dir := t.TempDir()
		var wait sync.WaitGroup
		slots := make(chan bool, 4)
		for i, form := range forms {
			wait.Go(func() {
				slots <- true
				defer func() { <-slots }()
				file := filepath.Join(dir, fmt.Sprintf("%s%d.c", list.name, i))
				if err := os.WriteFile(file, []byte(form.src+"\n"), 0o644); err != nil {
					t.Error(err)
				}
				cmd := exec.Command("gcc", "-w", "-c", "-o", os.DevNull, file)
				out, _ := cmd.CombinedOutput()
				if !strings.Contains(list.gcc, fmt.Sprint(cmd.ProcessState.ExitCode())) {
					t.Errorf("%s: gcc: %s\n%s", list.name, form.src, out)
				}
			})
		}
		wait.Wait()
	}
}

// TestRunTimeStructTwin: a program prints the same whether the bounds in its
// structures are constants or variables with these values.
func TestRunTimeStructTwin(t *testing.T) {
	requireProgRunner(t)
	src := []string{"testdata/vmstruct/abi/twin.c"}
	fixed, runTime := gastonOutput(t, src, "FIXED"), gastonOutput(t, src)
	if fixed != runTime || fixed == "" {
		t.Errorf("constants and variables differ: %s", firstDifference(runTime, fixed))
	}
	if checkGcc() {
		if got := refOutput(t, src, "-DFIXED"); got != fixed {
			t.Errorf("gcc: %s", firstDifference(fixed, got))
		}
	}
}

// TestRunTimeStructStack: copies for calls and the values of statement
// expressions are released, also on the way out of a block.
func TestRunTimeStructStack(t *testing.T) {
	requireProgRunner(t)
	want := "1425000\n14250000\n"
	if got := gastonOutput(t, []string{"testdata/vmstruct/abi/stack.c"}); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestRunTimeStructCalls: arguments and variable arguments travel as with gcc,
// also between its objects and gaston's.
func TestRunTimeStructCalls(t *testing.T) {
	requireProgRunner(t)
	want, err := os.ReadFile("testdata/vmstruct/abi/abi.out")
	if err != nil {
		t.Fatal(err)
	}
	const callee, caller = "testdata/vmstruct/abi/callee.c", "testdata/vmstruct/abi/caller.c"
	if got := gastonOutput(t, []string{callee, caller}); got != string(want) {
		t.Errorf("%s", firstDifference(got, string(want)))
	}
	if !checkGcc() {
		return
	}
	for _, src := range [][2]string{{callee, caller}, {caller, callee}} {
		obj := filepath.Join(t.TempDir(), "ours.o")
		if err := compileObjPath(src[0], obj, nil); err != nil {
			t.Fatal(err)
		}
		if got := refOutput(t, []string{obj, src[1]}); got != string(want) {
			t.Errorf("%s by gaston, %s by gcc: %s", src[0], src[1], firstDifference(got, string(want)))
		}
	}
}

// layoutMember is a member of a random structure: a bit-field if width >= 0,
// an array of factor*n+plus elements if factor > 0, else of plus elements.
type layoutMember struct {
	typ          string
	size         int
	factor, plus int
	width        int
	named        bool // of a bit-field
	packed       bool
	align        int
}

type layoutStruct struct {
	members []layoutMember
	packed  bool
	align   int
}

func randomLayout(r *rand.Rand) layoutStruct {
	types := []layoutMember{{typ: "char", size: 1}, {typ: "short", size: 2}, {typ: "int", size: 4}, {typ: "long", size: 8}, {typ: "__int128", size: 16}}
	s := layoutStruct{packed: r.Intn(7) == 0}
	if r.Intn(4) == 0 {
		s.align = []int{4, 16}[r.Intn(2)]
	}
	runTime := false
	for i, n := 0, 2+r.Intn(6); i < n; i++ {
		m := types[r.Intn(len(types))]
		m.width, m.packed = -1, r.Intn(10) == 0
		if r.Intn(3) == 0 {
			m.align = []int{2, 8, 16, 32}[r.Intn(4)]
		}
		switch kind := r.Intn(10); {
		case kind < 3 || i == n-1 && !runTime:
			m.factor, m.plus, runTime = 1+r.Intn(2), r.Intn(2), true
		case kind < 7 && m.size <= 8:
			m.width, m.align = r.Intn(m.size*8+1), 0
			m.named = m.width > 0 && r.Intn(6) > 0
			m.packed = m.packed && m.named // gaston has no attribute on an unnamed one
		default:
			m.plus = 1 + 2*r.Intn(2)
		}
		s.members = append(s.members, m)
	}
	return s
}

func (s layoutStruct) source() string {
	var b strings.Builder
	b.WriteString("struct S { ")
	for i, m := range s.members {
		fmt.Fprintf(&b, "unsigned %s ", m.typ)
		switch {
		case m.named:
			fmt.Fprintf(&b, "m%d : %d", i, m.width)
		case m.width >= 0:
			fmt.Fprintf(&b, ": %d", m.width)
		case m.factor > 0:
			fmt.Fprintf(&b, "m%d[%d * n + %d]", i, m.factor, m.plus)
		default:
			fmt.Fprintf(&b, "m%d[%d]", i, m.plus)
		}
		b.WriteString(layoutAttrs(m.packed, m.align) + "; ")
	}
	return b.String() + "}" + layoutAttrs(s.packed, s.align)
}

func layoutAttrs(packed bool, align int) (attrs string) {
	if packed {
		attrs = " __attribute__((packed))"
	}
	if align > 0 {
		attrs += fmt.Sprintf(" __attribute__((aligned(%d)))", align)
	}
	return attrs
}

// layout is the reference: size, alignment, and of each member that has a name
// the offset in bytes, of a bit-field first bit and width. The rules are
// written down once more, for a known n. A bit-field does not lie across a
// boundary of its type unless it is packed or behind an array of run-time size.
func (s layoutStruct) layout(n int) string {
	var out strings.Builder
	pos, align, behind := 0, max(1, s.align), false // pos in bits
	for _, m := range s.members {
		packed := s.packed || m.packed
		if m.width >= 0 {
			unit := m.size * 8
			if m.width == 0 || !packed && !behind && pos%unit+m.width > unit {
				pos = alignUp(pos, unit)
			}
			if m.width == 0 || !packed {
				align = max(align, m.size)
			}
			if m.named {
				fmt.Fprintf(&out, " %d:%d", pos, m.width)
			}
			pos += m.width
			continue
		}
		own := m.size
		if packed {
			own = 1
		}
		own = max(own, m.align)
		align = max(align, own)
		pos = alignUp(pos, own*8)
		fmt.Fprintf(&out, " %d", pos/8)
		pos += (m.factor*n + m.plus) * m.size * 8
		behind = behind || m.factor > 0
	}
	return fmt.Sprintf("%d %d%s\n", alignUp(pos, align*8)/8, align, out.String())
}

// TestRunTimeStructLayouts compares random structures with that reference. A
// bit-field is found by the bits that a store of ones sets, and a store must
// set no others.
func TestRunTimeStructLayouts(t *testing.T) {
	requireProgRunner(t)
	r := rand.New(rand.NewSource(13))
	var src, calls, want strings.Builder
	src.WriteString(`#include <stdio.h>
#include <string.h>
static void show(void *p, int n) {
	unsigned char *c = p; int first = -1, count = 0, last = -1;
	for (int i = 0; i < n * 8; i++) if (c[i / 8] >> (i % 8) & 1) { if (first < 0) first = i; last = i; count++; }
	printf(last - first + 1 == count ? " %d:%d" : " %d:%d in pieces", first, count);
}
`)
	for i := range 150 {
		s := randomLayout(r)
		fmt.Fprintf(&src, "static void f%d(int n) { %s s; printf(\"%%d %%d\", (int)sizeof s, (int)_Alignof(struct S));", i, s.source())
		for j, m := range s.members {
			switch {
			case m.named:
				fmt.Fprintf(&src, " memset(&s, 0, sizeof s); s.m%d = -1; show(&s, sizeof s);", j)
			case m.width < 0:
				fmt.Fprintf(&src, " printf(\" %%d\", (int)((char *)&s.m%d - (char *)&s));", j)
			}
		}
		src.WriteString(" printf(\"\\n\"); }\n")
		for _, n := range []int{0, 1, 2, 3, 5, 8} {
			fmt.Fprintf(&calls, " f%d(%d);\n", i, n)
			want.WriteString(s.layout(n))
		}
	}
	file := filepath.Join(t.TempDir(), "layouts.c")
	if err := os.WriteFile(file, []byte(src.String()+"int main(void) {\n"+calls.String()+" return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := gastonOutput(t, []string{file}); got != want.String() {
		t.Errorf("%s", firstDifference(got, want.String()))
	}
	if checkGcc() {
		if got := refOutput(t, []string{file}); got != want.String() {
			t.Errorf("gcc: %s", firstDifference(got, want.String()))
		}
	}
}

// TestRunTimeStructBitStores: a store into a bit-field in front of an array of
// run-time size does not write the array, also where that has no elements.
func TestRunTimeStructBitStores(t *testing.T) {
	array := &CType{Kind: TypeIntArray, Pointee: leafCType(TypeChar), Len: -1, SizeVar: "#size.1"}
	for _, tt := range []struct {
		front    []*Node
		from, to int
	}{
		{nil, 0, 1},
		{[]*Node{ctNode(KindVarDecl, leafCType(TypeChar), "c")}, 1, 2},
		{[]*Node{ctNode(KindVarDecl, leafCType(TypeShort), "c")}, 2, 3},
	} {
		bits := ctNode(KindVarDecl, leafCType(TypeInt), "b")
		bits.BitWidth = 5
		behind := ctNode(KindVarDecl, leafCType(TypeInt), "d")
		behind.BitWidth = 9
		var errs []string
		def := &Node{Kind: KindStructDef, Name: "s", Children: append(tt.front, bits, ctNode(KindVarDecl, array, "a"), behind)}
		sd := buildStructDef(def, &errs, map[string]*StructDef{})
		if len(errs) > 0 || sd.SizeVar == "" {
			t.Fatal(errs, sd.SizeVar)
		}
		f := sd.FindField("b")
		for _, p := range storePieces(f) {
			size, _ := scalarSize(p.kind)
			if at := f.mustOffset() + p.off; at < tt.from || at+size > tt.to {
				t.Errorf("a store writes bytes %d to %d, want %d to %d", at, at+size, tt.from, tt.to)
			}
		}
		for _, p := range storePieces(sd.FindField("d")) {
			if size, _ := scalarSize(p.kind); size != 1 {
				t.Errorf("behind the array a store has a unit of %d bytes", size)
			}
		}
	}
}

// TestRunTimeStructPedantic: what gcc says of such a member, once for each.
func TestRunTimeStructPedantic(t *testing.T) {
	const src = "void f(int n) { struct { int a[n]; char b[n][2]; int c; } s; union { int (*p)[n]; } u; struct { struct { int d[n]; } in; } t; }\n"
	const member, c90 = "a member of a structure or union cannot have a variably modified type", "ISO C90 forbids variable length array"
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	dir := tree(t, map[string]string{"t.c": src})
	for _, cc := range compilers {
		for _, tt := range []struct {
			opts         string
			members, c90 int
		}{{"-std=gnu17", 0, 0}, {"-std=gnu17 -pedantic", 5, 0}, {"-std=c90 -pedantic", 5, 4}, {"-Wvla", 0, 4}} {
			r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-c", "-o", os.DevNull, "t.c")...)
			if got := strings.Count(r.stderr, "warning:"); r.status != 0 || got != tt.members+tt.c90 ||
				strings.Count(r.stderr, member) != tt.members || strings.Count(r.stderr, c90) != tt.c90 {
				t.Errorf("%s %s: exit %d, want %d and %d warnings of the two kinds\n%s", cc, tt.opts, r.status, tt.members, tt.c90, r.stderr)
			}
		}
	}
}

// TestRunTimeStructAlloca: alloca in an operand beside the value of such a
// statement expression would be released with it. gcc keeps it; the code
// generator finds this and refuses it.
func TestRunTimeStructAlloca(t *testing.T) {
	const head = "void f(int n, void (*g)()) { struct S { int a[n]; } s; "
	dir := tree(t, map[string]string{
		"beside.c": head + "g(({ struct S t; t = s; t; }), __builtin_alloca(9)); }\n",
		"before.c": head + "g(__builtin_alloca(9), ({ struct S t; t = s; t; })); g(s, __builtin_alloca(9)); }\n",
	})
	for file, want := range map[string]string{"beside.c": "beside.c:1: alloca beside a statement expression", "before.c": ""} {
		r := runIn(t, dir, driverBin(t), "-c", "-o", os.DevNull, file)
		if (want == "") != (r.status == 0) || !strings.Contains(r.stderr, want) || strings.Contains(r.stderr, "goroutine") {
			t.Errorf("%s: exit %d, want %q\n%s", file, r.status, want, r.stderr)
		}
	}
}
