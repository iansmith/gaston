package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// attrPlaceSpecs are the attributes of TestAttrPlaces.
var attrPlaceSpecs = []string{
	"packed", "aligned(16)", "mode(DI)", `section(".mysec")`, "weak", `visibility("hidden")`, `alias("target")`, "used", "unused",
	"constructor", "cleanup(cl)", "noreturn", "always_inline", "no_instrument_function",
}

// attrPlaces are the places of TestAttrPlaces besides those of
// TestStdAttributes, which both spellings have: in statements (s), for an
// enum (e), in brackets (a) and in parentheses (g), in type names (y), for a
// struct or union (q), and in other declarations (d).
var attrPlaces = []struct{ id, src string }{
	{"s1", "void f(int c){ case_: if (c) @; }"},
	{"s2", "void f(int c){ if (c); else @; }"},
	{"s3", "void f(int c){ switch (c) { case 1: @; } }"},
	{"s4", "void f(int c){ switch (c) { default: @; } }"},
	{"s5", "void f(int c){ lab: @; goto lab; }"},
	{"s6", "void f(int c){ lab: @ c=1; goto lab; }"},
	{"s7", "void f(int c){ lab: @ {c=1;} goto lab; }"},
	{"s8", "void f(int c){ switch (c) { case 1: @ int v; v=1; } }"},
	{"s9", "void f(int c){ lab: @ int v; v=1; goto lab;}"},
	{"s10", "void f(void) @; void f(void) {} @; int z;"},
	{"s11", "void f(int c) { @ __extension__ int x; (void)x; }"},
	{"s12", "void f(int c) { @ _Static_assert(1,\"x\"); }"},
	{"s13", "void f(int c) { switch (c) { case 1: @ c = 1; } }"},
	{"s14", "void f(int c) { @ x; }"},
	{"s15", "typedef int T; void f(int c) { @ T x; (void)x; T: @ c = 1; }"},
	{"s16", "void f(int c) { @ __typeof__(c) i; (void)i; }"},
	{"s17", "void f(int c) { @ static i; (void)i; }"},
	{"s18", "int x asm(\"xx\") @;"},
	{"s19", "void f(int c) { if (c) @ int x; }"},
	{"s20", "void f(int c) { c = 1; @ (void)c; }"},
	{"e1", "enum e {A,B}; int z=sizeof(enum e @), y=_Alignof(enum e @);"},
	{"e2", "enum e {A,B} @ x; int z=sizeof x, y=_Alignof(enum e);"},
	{"e3", "enum @ e {A,B} x; int z=sizeof x, y=_Alignof(enum e);"},
	{"e4", "enum @ {A,B} x; int z=sizeof x, y=__alignof__(x);"},
	{"e5", "enum @ fwd;"},
	{"e6", "enum e {A @ , B @ = 4, C}; int c = C;"},
	{"e7", "enum e {A = 1 @ , B};"},
	{"a1", "int a[@ 3];"},
	{"a2", "void f(int p[@]);"},
	{"a3", "void f(int p[static @ 3]);"},
	{"a4", "void f(int p[@ static 3]);"},
	{"a5", "void f(int p[const @ 3]);"},
	{"a6", "void f(int [@ 3]);"},
	{"g1", "extern int (@ v); int v=1;"},
	{"g2", "extern int (@ f)(void);"},
	{"g3", "void f(int (@ p));"},
	{"g4", "typedef int (@ ty); int z=sizeof(ty);"},
	{"g5", "struct s {char c; int (@ m);}; int z=sizeof(struct s), y=_Alignof(struct s);"},
	{"g6", "extern int ((@ v)); int v=1;"},
	{"g7", "void f(void) { int (@ v); (void)v; }"},
	{"g8", "int y = _Alignof(int (@ *));"},
	{"g9", "int y = _Alignof(int (@ (*))(void));"},
	{"g10", "int y=sizeof((int @ *)0), x=sizeof((@ int)1);"},
	{"g11", "void f(@ int); void g(int @, @ int x, int y @); void h(int (*)(@ int));"},
	{"g12", "int f(int x) { return ((@ int)x) + sizeof(int @) + _Generic(x, int @: 1, default: 2); }"},
	{"g13", "void f(int c) { for (@ int i = 0; i < c; i++) ; }"},
	{"y1", "int y = _Alignof(int @ *);"},
	{"y2", "int y = _Alignof(int [3] @);"},
	{"y3", "int y = _Alignof(int (* @)(void));"},
	{"y4", "int z=sizeof(union @ u {int a;}), y=_Alignof(union u);"},
	{"y5", "__typeof__(int @) v; int z = sizeof v;"},
	{"y6", "_Alignas(int @) char v; int z=__alignof__(v);"},
	{"y7", "int f(__builtin_va_list ap) { return __builtin_va_arg(ap, int @); }"},
	{"y8", "int z = sizeof(__typeof__(target) @);"},
	{"y9", "int z = sizeof(_Atomic(int) @);"},
	{"q1", "struct s {char c; int i;}; int z=sizeof(struct s @), y=_Alignof(struct s @);"},
	{"q2", "struct s {char c; int i;}; int z=sizeof(const struct s * @), y=_Alignof(struct s @ *);"},
	{"q3", "struct {int a;} @ x; int z=sizeof x, y=__alignof__(x);"},
	{"q4", "struct @ s; struct s {char c; int a;} x; int z=sizeof x, y=__alignof__(x);"},
	{"q5", "struct @ s {char c; int a;} x; struct @ s y; int z=sizeof x, w=__alignof__(y);"},
	{"q6", "struct s @; struct s {char c; int a;} x; int z=sizeof x, w=__alignof__(x);"},
	{"q7", "struct s @ *y; struct s {char c; int a;} x; int z=sizeof x, w=__alignof__(y);"},
	{"q8", "void f(struct q {int a @; } *p);"},
	{"q9", "struct s { int a; @; int b; }; int z = sizeof(struct s);"},
	{"q10", "struct @ {int a;} @ x @;"},
	{"q11", "struct s {_Atomic(int) @ m; _Alignas(8) @ int n;};"},
	{"q12", "struct s @ {int a;};"},
	{"q13", "union u @ {int a;};"},
	{"d1", "void f(const @ int p) { (void)&p; }"},
	{"d2", "void f(void (*cb)(int) @);"},
	{"d3", "void f(void (* @ cb)(int));"},
	{"d4", "void f(int (* @ a)[3]);"},
	{"d5", "extern void (* @ fp)(void), w; void (*fp)(void);"},
	{"d6", "extern int * @ v; int *v;"},
	{"d7", "extern int ** @ * v; int ***v;"},
	{"d8", "extern int (* @ v)[3]; int (*v)[3];"},
	{"d9", "extern int (* const @ v)(void);"},
	{"d10", "@ x;"},
	{"d11", "@ g(void) { return 1; }"},
	{"d12", "int f(a, b) @ int a; int b; { return a; }"},
	{"d13", "int f(a, b) int a; @ int b; { return a; }"},
	{"d14", "int f(a, b) int a @; int b; { return a; }"},
	{"d15", "int x[2] @, y @ = 1;"},
	{"d16", "int x = 1 @;"},
	{"d17", "int x @ asm(\"xx\");"},
	{"d18", "@ @ int x; int @ @ y; int z @ @;"},
	{"d19", "int f(int x) @ { return x; }"},
	{"d20", "int x @[2];"},
	{"d21", "int f @(void);"},
	{"d22", "struct s {int x @ : 3;};"},
	{"d23", "void f(void) { struct s {int a;} @; int (*p)(void) @ = 0; (void)p; }"},
	{"d24", "int f(a) int (*a) @; { return *a; }"},
	{"d25", "int f(a) int @ a; { return a; }"},
	{"s21", "void f(int c) { if (c) @; else undef(); }"},
	{"s22", "void f(int c) { if (c) @ undef(); else undef(); }"},
	{"s23", "void f(int c) { if (c) @ undef(); }"},
	{"s24", "void f(int c) { while (c) @ undef(); }"},
	{"s25", "void f(int c) { do @ while (c); }"},
	{"s26", "void f(int c) { do @; while (c); }"},
	{"s27", "void f(int c) { if (c) @ @ undef(); }"},
	{"s28", "void f(int c) { if (c) lab: @ undef(); else undef(); }"},
	{"s29", "void f(int c) { if (c) @ lab: undef(); if (c) goto lab; }"},
	{"s30", "void f(int c) { switch (c) case 1: @ undef(); }"},
	{"s31", "void f(int c) { switch (c) case 1 ? 2 : 3: @ c = 1; }"},
	{"s32", "int f(int c) { if (c) @ return 1; return 2; }"},
	{"s33", "int f(int c) { for (; c; ) @ { c--; } return 2; }"},
	{"s34", "int f(int c) { @ g(); return c; }"},
	{"s35", "int f(int c) { @ c; return c; }"},
	{"s36", "int f(int c) { { int c = 1; } @ *p; return c; }"},
	{"d26", "int x, @ y;"},
	{"d27", "int x, @ *y, @ z = 1;"},
	{"d28", "struct s {int a, @ b;};"},
	{"d29", "typedef int A, @ B; A a; B b;"},
	{"d30", "void f(void) { int x, @ y = 2; for (int i = 0, @ j = 1; i; ) ; use(&x); use(&y); }"},
	{"d31", "int f(a, b) int a, @ b; { return a; }"},
	{"d32", "int f(a, b) int a @, b; { return a; }"},
	{"d33", "int f(a, b) int @ a, b; { return a; }"},
	{"d34", "int f(a, b) const @ int a; int b; { return a; }"},
	{"d35", "struct s {int a; @ __extension__ int b;};"},
	{"d36", "struct s {int @ : 3; @ int : 3; @ int c : 3, d;};"},
	{"d37", "__extension__ @ int b;"},
	{"d38", "void g(int [3] @, int (*)(void) @, int * @, int () @);"},
	{"d39", "int (x @);"},
	{"d40", "int (*x @);"},
	{"d41", "void g(int, int (x @));"},
	{"d42", "typedef int T; T @ (x); T @ y; T @ *z; T (@ w);"},
	{"d43", "int undef2(void), @ g(void);"},
	{"d44", "struct s {@ a;};"},
	{"d45", "int f(int); __typeof__(f) g @; __typeof__(&f) h @; __typeof__(f) *i @;"},
}

// attrNullPlaces are the places of the attributes of a null statement, which
// only fallthrough and assume are.
var attrNullPlaces = []struct{ id, src string }{
	{"n1", "void f(int c) { switch (c) { case 1: undef(); @; } }"},
	{"n2", "void f(int c) { switch (c) { case 1: if (c) @; else undef(); default: ; } }"},
	{"n3", "void f(int c) { switch (c) { case 1: if (c) @ undef(); default: ; } }"},
	{"n4", "void f(int c) { switch (c) { case 1: undef(); @ int x; default: ; } }"},
	{"n5", "void f(int c) { switch (c) { case 1: undef(); @ default: ; } }"},
	{"n6", "void f(int c) { switch (c) { case 1: undef(); lab: @; default: ; } if (c) goto lab; }"},
	{"n7", "void f(void) @; int v @; struct s {int a @;}; typedef int T @; enum e {A @};"},
	{"n8", "void f(int a @, int * @ p); unsigned long sz = sizeof(int @);"},
}

const attrPlaceFile = "testdata/attrplace/gcc13.txt"

// attrPlaceDiffers lists the cells of TestAttrPlaces in which gaston does not
// do what gcc 13 does, by the reason, in the way of stdAttrDiffers.
var attrPlaceDiffers = map[string]string{
	"mode for a variable whose address initializes a pointer to int: a warning in gcc, an error in gaston, as incompatible pointers are everywhere": `
		mode: V4b`,
	"section for a static object of a block: an error (TestAttrErrors); gcc puts it there": `
		section: B6 B7 s17`,
	"gcc calls the cleanup function for an extern variable, in a block, and checks its parameter in any place; to gaston a wrong pointer is an error where it makes the call and nothing where it makes none": `
		cleanup: B8 d5 d6 d8 d9 d23 s36`,
	"no warning for a function declared noreturn that returns ('noreturn' function does return, function declared 'noreturn' has a 'return' statement)": `
		noreturn: F1 F1e F2 F4 F5 F12 F14 O1 O5 F20 s10 d11`,
	"gcc compiles nothing after the call through a pointer to a noreturn function, gaston does: other code, the same program": `
		noreturn: F8 F10 F11`,
	"a pointer to a noreturn function and one to a function that is not are different types to gcc": `
		noreturn: d5`,
	"gcc expands the call of an always_inline function in line with -O0 too, and it is an error if there is no body to expand": `
		always_inline: F1 F2 F4 F5 F12 F13 F14 F15 O5 F20`,
	"gcc has the name of a typedef in a warning, and what it stands for behind aka": `
		packed: d42`,
	"va_arg takes an over-aligned int from the next aligned place in gcc, though the caller does not put it there": `
		aligned: y7`,
	"a variable that is aligned so stands in another place of the frame, or in the same one in only one of the compilers": `
		aligned: B1 B2 B3 B4 B5 S14 S17 N6 s8 s16 g13`,
	"an alias for something that the object file does not define, or that a definition follows": `
		alias: d5 d9`,
	"gaston writes the symbol of a weak variable that nothing refers to": `
		weak: d9`,
}

var attrNullDiffers = map[string]string{
	"no warning for a fallthrough that no case label follows (attribute 'fallthrough' not preceding a case label or default label)": `
		fallthrough: n1`,
}

// attrPlaceVerdict is what a compiler does with the attribute spec in the
// place src: "error", or whether the object file is the one of the source
// without it (=) or another (!), and the warnings that this source does not
// get, with % for the name of the attribute.
func attrPlaceVerdict(cc stdAttrCompiler, dir, src, spec string, none []byte, noneWarnings []string) string {
	obj, warnings := cc(dir, stdAttrPrelude+strings.ReplaceAll(src, "@", "__attribute__(("+spec+"))")+"\n")
	if obj == nil {
		return "error"
	}
	name, _, _ := strings.Cut(spec, "(")
	verdict := "!"
	if none != nil && bytes.Equal(obj, none) {
		verdict = "="
	}
	slices.Sort(warnings)
	for _, w := range slices.Compact(warnings) {
		if !slices.Contains(noneWarnings, w) {
			verdict += " | " + strings.ReplaceAll(w, "'"+name+"'", "'%'")
		}
	}
	return verdict
}

// attrPlaceTable compiles every source of the matrix, and returns for each
// place its verdicts, one for each of specs.
func attrPlaceTable(t *testing.T, cc stdAttrCompiler, specs []string, places []struct{ id, src string }, jobs int) [][]string {
	table := make([][]string, len(places))
	next := make(chan int)
	var wg sync.WaitGroup
	for range jobs {
		dir := t.TempDir()
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				none, warnings := cc(dir, stdAttrPrelude+strings.ReplaceAll(places[i].src, "@", "")+"\n")
				for _, spec := range specs {
					table[i] = append(table[i], attrPlaceVerdict(cc, dir, places[i].src, spec, none, warnings))
				}
			}
		}()
	}
	for i := range places {
		next <- i
	}
	close(next)
	wg.Wait()
	return table
}

// attrPlaceText is the table as testdata/attrplace/gcc13.txt has it: a line
// for each place, and one for each verdict with the attributes that get it.
func attrPlaceText(specs []string, places []struct{ id, src string }, table [][]string) string {
	var b strings.Builder
	b.WriteString("# What gcc 13.3 for aarch64 does with -O0 -c for __attribute__((a)) in each place of\n" +
		"# TestAttrPlaces (attrplace_test.go): see attrPlaceVerdict.\n" +
		"# UPDATE_ATTRPLACE=1 GASTON_CHECK_GCC=1 go test -run TestAttrPlaces writes this file.\n")
	for i, p := range places {
		b.WriteString(p.id + " " + p.src + "\n")
		seen := map[string]bool{}
		for _, verdict := range table[i] {
			if seen[verdict] {
				continue
			}
			seen[verdict] = true
			var names []string
			for col, spec := range specs {
				if table[i][col] == verdict {
					name, _, _ := strings.Cut(spec, "(")
					names = append(names, name)
				}
			}
			b.WriteString("\t" + strings.Join(names, " ") + ": " + verdict + "\n")
		}
	}
	return b.String()
}

// TestAttrPlaces: __attribute__ gets in every place the verdict that gcc 13
// gives it there, error or warning, with gcc's text, and it changes the
// object file or not. testdata/attrplace/gcc13.txt has what gcc does, which
// GASTON_CHECK_GCC=1 compares with the gcc of the host.
func TestAttrPlaces(t *testing.T) {
	checkAttrPlaces(t, attrPlaceFile, attrPlaceSpecs, slices.Concat(stdAttrPositions, attrPlaces), attrPlaceDiffers)
}

// TestAttrNullPlaces is TestAttrPlaces for the attributes of a null statement.
func TestAttrNullPlaces(t *testing.T) {
	checkAttrPlaces(t, "testdata/attrplace/null.txt", []string{"fallthrough", "assume(1)"}, attrNullPlaces, attrNullDiffers)
}

// TestAttrPrograms: what attributes change in the places that gcc has for
// them shows when the program runs.
func TestAttrPrograms(t *testing.T) {
	for _, name := range []string{"effects", "twice"} {
		t.Run(name, func(t *testing.T) {
			checkGccProgram(t, "testdata/attrplace/"+name+".want", "testdata/attrplace/"+name+".c")
		})
	}
}

func checkAttrPlaces(t *testing.T, file string, specs []string, places []struct{ id, src string }, differs map[string]string) {
	if checkGcc() {
		requireInterop(t)
		text := attrPlaceText(specs, places, attrPlaceTable(t, stdAttrGcc(t), specs, places, 4))
		if os.Getenv("UPDATE_ATTRPLACE") != "" {
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if have, err := os.ReadFile(file); err != nil || string(have) != text {
			t.Fatalf("%s is not what gcc does: %v\n%s", file, err, firstDifference(text, string(have)))
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	gcc, place := map[string]string{}, "" // by "attribute place"
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "\t") {
			place, _, _ = strings.Cut(line, " ")
			continue
		}
		names, verdict, _ := strings.Cut(line[1:], ": ")
		for _, name := range strings.Fields(names) {
			gcc[name+" "+place] = verdict
		}
	}
	listed := map[string]bool{}
	for _, cells := range differs {
		for _, group := range strings.Split(cells, ";") {
			attr, places, _ := strings.Cut(group, ":")
			for _, place := range strings.Fields(places) {
				key := strings.TrimSpace(attr) + " " + place
				if listed[key] {
					t.Errorf("%s is listed twice", key)
				}
				listed[key] = true
			}
		}
	}
	table := attrPlaceTable(t, stdAttrGaston(t), specs, places, 1)
	for i, p := range places {
		for col, spec := range specs {
			name, _, _ := strings.Cut(spec, "(")
			key, got := name+" "+p.id, table[i][col]
			want, ok := gcc[key]
			if !ok {
				t.Fatalf("%s has no verdict for %s", file, key)
			}
			switch {
			case got == want && listed[key]:
				t.Errorf("%s is listed and does not differ: %s", key, got)
			case got != want && !listed[key]:
				t.Errorf("%s: %s\n%s\nwith gcc: %s", key, p.src, got, want)
			}
			delete(listed, key)
			delete(gcc, key)
		}
	}
	for key := range listed {
		t.Errorf("%s is listed and is no cell", key)
	}
	for key := range gcc {
		t.Errorf("%s has %s, which is no cell", file, key)
	}
}
