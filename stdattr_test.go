package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

// The attributes of TestStdAttributes: those that change the layout, the
// symbols or the code, one that gaston ignores and one that it refuses, each
// as [[gnu::a]] and as __attribute__((a)), and the attributes of the standard.
var stdAttrColumns = []struct {
	name, spec string
	standard   bool
}{
	{"packed", "packed", false},
	{"aligned", "aligned(32)", false},
	{"mode", "mode(DI)", false},
	{"section", "section(\".mysec\")", false},
	{"weak", "weak", false},
	{"visibility", "visibility(\"hidden\")", false},
	{"constructor", "constructor", false},
	{"destructor", "destructor", false},
	{"used", "used", false},
	{"alias", "alias(\"target\")", false},
	{"cleanup", "cleanup(cl)", false},
	{"noreturn", "noreturn", false},
	{"always_inline", "always_inline", false},
	{"gnu_inline", "gnu_inline", false},
	{"returns_twice", "returns_twice", false},
	{"no_instrument_function", "no_instrument_function", false},
	{"copy", "copy(cv)", false},
	{"unused", "unused", false},
	{"vector_size", "vector_size(16)", false},
	{"transparent_union", "transparent_union", false},
	{"[[deprecated]]", "deprecated", true},
	{"[[fallthrough]]", "fallthrough", true},
	{"[[maybe_unused]]", "maybe_unused", true},
	{"[[nodiscard]]", "nodiscard", true},
	{"[[noreturn]]", "noreturn", true},
	{"[[_Noreturn]]", "_Noreturn", true},
}

// stdAttrPrelude is what the sources of TestStdAttributes begin with.
const stdAttrPrelude = "void cl(int *p); extern int cv __attribute__((aligned(64)));\nint target = 3; void undef(void); void use(void *);\n"

// stdAttrPositions are the places of TestStdAttributes: where the attribute
// stands is marked @. What the attribute changes there shows in the object
// file: in a size or an alignment, a symbol, a section or the code.
var stdAttrPositions = []struct{ id, src string }{
	{"V1", "@ int v = 1; unsigned long sz = sizeof v, al = __alignof__(v);"},
	{"V1b", "@ int v = 1, w = 2; unsigned long sz = sizeof w, al = __alignof__(w);"},
	{"V2", "int @ v = 1; unsigned long sz = sizeof v, al = __alignof__(v);"},
	{"V2b", "int @ v = 1, w = 2; unsigned long sz = sizeof w, al = __alignof__(w);"},
	{"V3", "int v @ = 1; unsigned long sz = sizeof v, al = __alignof__(v);"},
	{"V3b", "int v @ = 1, w = 2; unsigned long sz = sizeof w, al = __alignof__(w), sv = sizeof v, av = __alignof__(v);"},
	{"V3c", "int v = 1, w @ = 2; unsigned long sz = sizeof w, al = __alignof__(w), sv = sizeof v, av = __alignof__(v);"},
	{"V4", "extern @ int v; int v = 1;"},
	{"V4b", "static @ int v = 1; int *pv = &v;"},
	{"V4c", "const @ int v = 1;"},
	{"V4d", "int @ const v = 1;"},
	{"V4e", "int @ long v = 1;"},
	{"V4f", "@ extern int v; int v = 1; unsigned long sz = sizeof v, al = __alignof__(v);"},
	{"V5", "int * @ pv = 0; unsigned long sz = sizeof pv, al = __alignof__(pv), s2 = sizeof *pv;"},
	{"V6", "int av[3] @ = {1}; unsigned long sz = sizeof av, al = __alignof__(av);"},
	{"V7", "int v = 1 @;"},
	{"V8", "extern int v @; int v = 1; unsigned long sz = sizeof v, al = __alignof__(v);"},
	{"B1", "void fn(void) { @ int v = 1; use(&v); }"},
	{"B2", "void fn(void) { int @ v = 1; use(&v); }"},
	{"B3", "void fn(void) { int v @ = 1; use(&v); }"},
	{"B4", "void fn(void) { for (@ int i = 0; i < 2; i++) use(&i); }"},
	{"B5", "void fn(void) { for (int i @ = 0; i < 2; i++) use(&i); }"},
	{"B6", "void fn(void) { static @ int v = 1; use(&v); }"},
	{"B7", "void fn(void) { @ static int v = 1; use(&v); }"},
	{"B8", "void fn(void) { @ extern int ev; use(&ev); }"},
	{"F1", "@ void f(void); void f(void) {} void g(void) { f(); undef(); }"},
	{"F1s", "@ static inline void f(void) {} "},
	{"F1e", "@ extern inline void f(void) {} "},
	{"F2", "void @ f(void); void f(void) {} void g(void) { f(); undef(); }"},
	{"F3", "void f @ (void); void f(void) {} void g(void) { f(); undef(); }"},
	{"F3s", "static inline void f @ (void) {} "},
	{"F3e", "extern inline void f @ (void) {} "},
	{"F4", "void f(void) @; void f(void) {} void g(void) { f(); undef(); }"},
	{"F5", "@ void f(void) {} void g(void) { f(); undef(); }"},
	{"F6", "void f @ (void) {} void g(void) { f(); undef(); }"},
	{"F7", "void f(void) @ {} void g(void) { f(); undef(); }"},
	{"F8", "void (* @ fp)(void); void g(void) { fp(); undef(); }"},
	{"F9", "void (*fp @)(void); void g(void) { fp(); undef(); }"},
	{"F10", "void (*fp)(void) @; void g(void) { fp(); undef(); }"},
	{"F11", "@ void (*fp)(void); void g(void) { fp(); undef(); }"},
	{"F12", "static @ void f(void) {} void g(void) { f(); }"},
	{"F13", "extern @ void f(void); void g(void) { f(); undef(); }"},
	{"F14", "static inline @ void f(void) {} void g(void) { f(); }"},
	{"F15", "_Noreturn @ void f(void); void g(void) { f(); }"},
	{"T1", "struct @ s { char c; int i; }; unsigned long sz = sizeof(struct s), al = _Alignof(struct s);"},
	{"T1u", "union @ u { char c[5]; int i; }; unsigned long sz = sizeof(union u), al = _Alignof(union u);"},
	{"T1a", "struct @ { char c; int i; } x; unsigned long sz = sizeof(x), al = __alignof__(x);"},
	{"T2", "struct s @ { char c; int i; }; unsigned long sz = sizeof(struct s), al = _Alignof(struct s);"},
	{"T3", "struct s { char c; int i; } @; unsigned long sz = sizeof(struct s), al = _Alignof(struct s);"},
	{"T4", "struct s { char c; int i; } @ x; unsigned long sz = sizeof(struct s), al = _Alignof(struct s), sx = sizeof x, ax = __alignof__(x);"},
	{"T4b", "struct s { char c; int i; } x @; unsigned long sz = sizeof(struct s), al = _Alignof(struct s), sx = sizeof x, ax = __alignof__(x);"},
	{"T5", "struct s { char c; @ int i; }; unsigned long sz = sizeof(struct s), al = _Alignof(struct s);"},
	{"T6", "struct s { char c; int i @; }; unsigned long sz = sizeof(struct s), al = _Alignof(struct s);"},
	{"T7", "struct s { char c; int @ i; }; unsigned long sz = sizeof(struct s), al = _Alignof(struct s);"},
	{"T7b", "struct s { char c; int i @, j; char d; }; unsigned long sz = sizeof(struct s), al = _Alignof(struct s);"},
	{"T7c", "struct s { char c; @ int i, j; char d; }; unsigned long sz = sizeof(struct s), al = _Alignof(struct s);"},
	{"T8", "@ struct s { char c; int i; }; unsigned long sz = sizeof(struct s), al = _Alignof(struct s);"},
	{"T9", "@ struct s { char c; int i; } x; unsigned long sz = sizeof(struct s), al = _Alignof(struct s), sx = sizeof x, ax = __alignof__(x);"},
	{"T9b", "struct @ s; struct s { char c; int i; }; unsigned long sz = sizeof(struct s), al = _Alignof(struct s);"},
	{"T9c", "struct s { char c; int i; }; struct @ s x; unsigned long sz = sizeof(struct s), al = _Alignof(struct s), sx = sizeof x, ax = __alignof__(x);"},
	{"T10", "@ typedef int t; t x = 1; unsigned long sz = sizeof(t), al = _Alignof(t);"},
	{"T10b", "typedef @ int t; t x = 1; unsigned long sz = sizeof(t), al = _Alignof(t);"},
	{"T10c", "typedef int @ t; t x = 1; unsigned long sz = sizeof(t), al = _Alignof(t);"},
	{"T10d", "typedef int t @; t x = 1; unsigned long sz = sizeof(t), al = _Alignof(t);"},
	{"T10e", "typedef struct { char c; int i; } @ t; unsigned long sz = sizeof(t), al = _Alignof(t);"},
	{"T10f", "typedef struct { char c; int i; } t @; unsigned long sz = sizeof(t), al = _Alignof(t);"},
	{"T10g", "typedef struct @ { char c; int i; } t; unsigned long sz = sizeof(t), al = _Alignof(t);"},
	{"T10h", "@ typedef struct { char c; int i; } t; unsigned long sz = sizeof(t), al = _Alignof(t);"},
	{"T11", "enum @ e { A, B }; unsigned long sz = sizeof(enum e), al = _Alignof(enum e);"},
	{"T11b", "enum e { A @, B }; unsigned long sz = sizeof(enum e), al = _Alignof(enum e);"},
	{"T11c", "enum e { A @ = 3, B }; unsigned long sz = sizeof(enum e), al = _Alignof(enum e), b = B;"},
	{"T11d", "enum e { A, B } @; unsigned long sz = sizeof(enum e), al = _Alignof(enum e);"},
	{"T11e", "enum e { A = 3 @, B }; unsigned long sz = sizeof(enum e);"},
	{"T11f", "enum e @ { A, B }; unsigned long sz = sizeof(enum e);"},
	{"T12", "struct s { char c; int b @ : 3; }; unsigned long sz = sizeof(struct s), al = _Alignof(struct s);"},
	{"T12b", "struct s { char c; int b : 3 @; }; unsigned long sz = sizeof(struct s), al = _Alignof(struct s);"},
	{"P1", "void f(@ int p) { use(&p); }"},
	{"P2", "void f(int @ p) { use(&p); }"},
	{"P3", "void f(int p @) { use(&p); }"},
	{"P4", "void f(@ int);"},
	{"P5", "void f(int @);"},
	{"P6", "void f(int * @);"},
	{"P7", "void f(int p[@ 3]);"},
	{"P8", "void f(int p[3] @);"},
	{"S1", "@; int v;"},
	{"S2", "void fn(void) { @; }"},
	{"S3", "void fn(void) { int x; @ x = 1; use(&x); }"},
	{"S4", "void fn(void) { @ return; }"},
	{"S5", "void fn(void) { @ { use(0); } }"},
	{"S6", "void fn(int c) { @ if (c) use(0); else @ use(0); }"},
	{"S7", "void fn(int c) { @ while (c) c--; @ for (;;) break; @ do c++; while (c < 3); @ switch (c) { default: ; } }"},
	{"S8", "void fn(int c) { @ lab: ; if (c) goto lab; }"},
	{"S9", "void fn(int c) { lab: @ ; if (c) goto lab; }"},
	{"S10", "void fn(int c) { lab @ : ; if (c) goto lab; }"},
	{"S11", "void fn(int c) { switch (c) { @ case 1: use(0); @ default: use(0); } }"},
	{"S12", "void fn(int c) { for (;;) { if (c) @ break; if (c > 1) @ continue; @ goto out; } out: ; }"},
	{"S13", "void fn(int c) { if (c) @ ; }"},
	{"S14", "void fn(void) { @ @ int v = 1; use(&v); }"},
	{"S15", "void fn(void) { int x = 1; x @; }"},
	{"S16", "void fn(void) { undef @ (); }"},
	{"S17", "void fn(void) { use(0); @ int v = 1; use(&v); }"},
	{"S18", "void fn(void) { lab: @ int v = 1; use(&v); goto lab; }"},
	{"N1", "unsigned long sz = sizeof(int @), al = _Alignof(int @);"},
	{"N2", "unsigned long sz = sizeof(int * @), al = _Alignof(int * @);"},
	{"N3", "long x = 1; void fn(void) { use((void *)(long)(int @)x); }"},
	{"N4", "unsigned long sz = sizeof(struct @ s { char c; int i; });"},
	{"N5", "unsigned long sz = sizeof(@ int);"},
	{"N6", "void fn(void) { use(&(int @){1}); }"},
	{"N7", "unsigned long sz = sizeof(int [3] @), al = _Alignof(int [3] @);"},
	{"N8", "unsigned long sz = sizeof(int (*)(void) @);"},
	{"O1", "@ int f(a) int a; { return a; }"},
	{"O2", "int f(a) @ int a; { return a; }"},
	{"O3", "@ _Static_assert(1, \"x\");"},
	{"O4", "@ __asm__(\"nop\");"},
	{"O5", "@ int f(void), v; int f(void) { return 1; } void g(void) { f(); undef(); } unsigned long sz = sizeof v, al = __alignof__(v);"},
	{"V5b", "int * @ const pc = 0; unsigned long sz = sizeof pc, al = __alignof__(pc);"},
	{"V5c", "int * const @ pc = 0;"},
	{"V5d", "int @ * pv = 0; unsigned long sz = sizeof pv, al = __alignof__(pv), s2 = sizeof *pv, a2 = __alignof__(*pv);"},
	{"V6b", "int av[2][3] @ = {{1}}; unsigned long sz = sizeof av, al = __alignof__(av);"},
	{"V9", "__attribute__((unused)) @ int v = 1;"},
	{"V10", "@ __attribute__((unused)) int v = 1; unsigned long sz = sizeof v, al = __alignof__(v);"},
	{"T9d", "struct s { char c; int i; }; struct s @ x; unsigned long sz = sizeof(struct s), al = _Alignof(struct s), sx = sizeof x, ax = __alignof__(x);"},
	{"T9e", "enum e { A, B }; enum @ e x;"},
	{"T9f", "enum e { A, B }; enum @ e; unsigned long sz = sizeof(enum e);"},
	{"T13", "struct s { char c; int (*fp @)(void); }; unsigned long sz = sizeof(struct s), al = _Alignof(struct s);"},
	{"P9", "void f(void (*cb @)(int)) { use(&cb); }"},
	{"N9", "struct s { char c; int i; }; unsigned long al = _Alignof(struct s @), sz = sizeof(struct s @);"},
	{"O6", "__typeof__(int) @ v = 1; unsigned long sz = sizeof v, al = __alignof__(v);"},
	{"V11", "int (v) @ = 1; unsigned long sz = sizeof v, al = __alignof__(v);"},
	{"V12", "int (*pv) @ = 0; unsigned long sz = sizeof pv, al = __alignof__(pv);"},
	{"V13", "int (*pa) @ [3]; unsigned long sz = sizeof pa, al = __alignof__(pa);"},
	{"V14", "int (*pa)[3] @; unsigned long sz = sizeof *pa, al = __alignof__(*pa);"},
	{"F18", "void (f) @ (void); void f(void) {} void g(void) { f(); undef(); }"},
	{"F19", "void (*fp(void) @)(int); void g(void) { fp(); undef(); }"},
	{"F20", "void f() @; void f() {} void g(void) { f(); undef(); }"},
	{"T14", "@ enum e { A, B } x; unsigned long sz = sizeof x, se = sizeof(enum e);"},
	{"T15", "@ struct s { char c; int i; } x; unsigned long sz = sizeof x, ss = sizeof(struct s), al = __alignof__(x), as = _Alignof(struct s);"},
	{"T16", "enum e { A, B } x @; unsigned long sz = sizeof x, se = sizeof(enum e);"},
	{"N10", "unsigned long sz = sizeof(int (*) @), al = _Alignof(int (*) @);"},
	{"N11", "unsigned long sz = sizeof(int (*)[3] @), al = _Alignof(int (*)[3] @);"},
}

// stdAttrCell is what a compiler does with an attribute in brackets in one
// place, as three characters:
//
//	the source is rejected (E), or accepted with a warning that the source
//	without the attribute does not get (w), or accepted without one (.);
//	the object file is the one of the source without the attribute (=) or
//	another (!);
//	the object file is the one of the source with __attribute__((a)) in the
//	same place (=) or another (!), or that source is rejected (x).
//
// A source that is rejected has "-" for its object file, and an attribute of
// the standard has it in the third place.
type stdAttrCell string

func (c stdAttrCell) rejected() bool { return c[0] == 'E' }

// meaning is the cell without what only a warning tells.
func (c stdAttrCell) meaning() string {
	if c.rejected() {
		return "E"
	}
	return string(c[1])
}

// stdAttrCompiler compiles src in dir, and returns the object file, nil if
// src is rejected, and the texts of the warnings.
type stdAttrCompiler func(dir, src string) (obj []byte, warnings []string)

func stdAttrSources(col, pos int) (brackets, old, none string) {
	c, tmpl := stdAttrColumns[col], stdAttrPrelude+stdAttrPositions[pos].src+"\n"
	form := "[[gnu::" + c.spec + "]]"
	if c.standard {
		form = "[[" + c.spec + "]]"
	} else {
		old = strings.ReplaceAll(tmpl, "@", "__attribute__(("+c.spec+"))")
	}
	return strings.ReplaceAll(tmpl, "@", form), old, strings.ReplaceAll(tmpl, "@", "")
}

// stdAttrRow returns the cells of the position pos, one for each attribute.
func stdAttrRow(cc stdAttrCompiler, dir string, pos int) []stdAttrCell {
	_, _, none := stdAttrSources(0, pos)
	noneObj, noneWarnings := cc(dir, none)
	cells := make([]stdAttrCell, len(stdAttrColumns))
	for col := range stdAttrColumns {
		brackets, old, _ := stdAttrSources(col, pos)
		obj, warnings := cc(dir, brackets)
		if obj == nil {
			cells[col] = "E--"
			continue
		}
		cell := []byte(".!-")
		if slices.ContainsFunc(warnings, func(w string) bool { return !slices.Contains(noneWarnings, w) }) {
			cell[0] = 'w'
		}
		if noneObj != nil && bytes.Equal(obj, noneObj) {
			cell[1] = '='
		}
		if old != "" {
			switch oldObj, _ := cc(dir, old); {
			case oldObj == nil:
				cell[2] = 'x'
			case bytes.Equal(obj, oldObj):
				cell[2] = '='
			default:
				cell[2] = '!'
			}
		}
		cells[col] = stdAttrCell(cell)
	}
	return cells
}

var stdAttrWarning = regexp.MustCompile(`warning: (.*)`)

func stdAttrGaston(t *testing.T) stdAttrCompiler {
	return func(dir, src string) (obj []byte, warnings []string) {
		c, o := filepath.Join(dir, "t.c"), filepath.Join(dir, "t.o")
		os.Remove(o)
		if err := os.WriteFile(c, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		diags, err := quietly(t, func() (err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("%v", r)
				}
			}()
			return compileObjPath(c, o, nil)
		})
		if err != nil {
			return nil, nil
		}
		if obj, err = os.ReadFile(o); err != nil {
			t.Fatal(err)
		}
		for _, m := range stdAttrWarning.FindAllStringSubmatch(diags, -1) {
			warnings = append(warnings, m[1])
		}
		return obj, warnings
	}
}

func stdAttrGcc(t *testing.T) stdAttrCompiler {
	class := regexp.MustCompile(` \[-W[^\]]*\]$`)
	return func(dir, src string) (obj []byte, warnings []string) {
		c, o := filepath.Join(dir, "t.c"), filepath.Join(dir, "t.o")
		if err := os.WriteFile(c, []byte(src), 0o644); err != nil {
			t.Error(err)
			return nil, nil
		}
		cmd := exec.Command("gcc", "-O0", "-c", "-o", "t.o", "t.c")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "LC_ALL=C")
		out, err := cmd.CombinedOutput()
		if err != nil {
			return nil, nil
		}
		if obj, err = os.ReadFile(o); err != nil {
			t.Error(err)
			return nil, nil
		}
		for _, m := range stdAttrWarning.FindAllStringSubmatch(string(out), -1) {
			warnings = append(warnings, class.ReplaceAllString(m[1], ""))
		}
		return obj, warnings
	}
}

const stdAttrFile = "testdata/stdattr/gcc13.txt"

// stdAttrGccRows compiles every source of the matrix with gcc.
func stdAttrGccRows(t *testing.T) [][]stdAttrCell {
	rows := make([][]stdAttrCell, len(stdAttrPositions))
	var wg sync.WaitGroup
	next := make(chan int)
	for range 4 {
		dir := t.TempDir()
		wg.Add(1)
		go func() {
			defer wg.Done()
			cc := stdAttrGcc(t)
			for pos := range next {
				rows[pos] = stdAttrRow(cc, dir, pos)
			}
		}()
	}
	for pos := range stdAttrPositions {
		next <- pos
	}
	close(next)
	wg.Wait()
	return rows
}

func stdAttrText(rows [][]stdAttrCell) string {
	var b strings.Builder
	b.WriteString("# What gcc 13.3 for aarch64 does with -O0 -c for an attribute in brackets, [[gnu::a]]\n" +
		"# or [[a]], in each place of TestStdAttributes (stdattr_test.go): see stdAttrCell.\n" +
		"# UPDATE_STDATTR=1 GASTON_CHECK_GCC=1 go test -run TestStdAttributes writes this file.\n")
	b.WriteString("place")
	for _, c := range stdAttrColumns {
		b.WriteString(" " + c.name)
	}
	b.WriteString("\n")
	for pos, row := range rows {
		b.WriteString(stdAttrPositions[pos].id)
		for _, cell := range row {
			b.WriteString(" " + string(cell))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// stdAttrDiffers lists the cells in which gaston does not do what gcc 13
// does, by the reason: "attribute: places" for each attribute, separated by
// semicolons.
var stdAttrDiffers = map[string]string{
	"vector_size is one of the attributes that gaston refuses wherever they stand (attrs.go); gcc makes a vector type of it or ignores it": `
		vector_size: V5 V5b V5d V6 V6b V14 B8 T5 T6 T7 T7b T7c T8 T9f T11b T11c T11d T12 T13 T14 T16 P1 P2 P3 P4 P5 P6 P8
			S1 S2 S3 S4 S5 S6 S7 S9 S12 N1 N2 N6 N7 N8 N11`,
	"weak and alias for a member, a typedef name or a parameter, which have no symbol: an error (TestAttrErrors); gcc ignores them with a warning": `
		weak: T5 T6 T7b T7c T10 T10d T10f T10h T12 T13 P1 P3 P4 P9;
		alias: T5 T6 T7b T7c T10 T10d T10f T10h T12 T13 P1 P3 P4 P9`,
	"section for a static object of a block: an error (TestAttrErrors); gcc puts it there": `
		section: B7`,
	"cleanup on an extern declaration in a block: gcc calls the function when the block ends, gaston does not": `
		cleanup: B8`,
	"void with an attribute that gcc ignores on it is another type than void to gcc, and the definition of f has conflicting types": `
		aligned: F2; visibility: F2; unused: F2`,
	"gcc expands the call of an always_inline function in line with -O0 too: other code, the same program": `
		always_inline: F1 F3 F5 F6 O5`,
	"gcc compiles nothing after the call through a pointer to a noreturn function, gaston does: other code, the same program": `
		noreturn: F9 F11`,
	"the caller of a returns_twice function keeps what it computes in its frame: other code than without the attribute, where gcc -O0 has the same": `
		returns_twice: F1 F2 F3 F4 F5 F6 F20 O5`,
	"gcc's code for a parameter of an over-aligned type is other code, though it does not align the parameter in the frame either": `
		aligned: P2`,
}

// stdAttrWarns lists, as stdAttrDiffers does, the cells in which gaston does
// what gcc 13 does and only the warning differs: gcc gives one that gaston
// does not have.
var stdAttrWarns = map[string]string{
	"no warning for the use of a name or a type that is declared deprecated ('v' is deprecated, type is deprecated)": `
		[[deprecated]]: V1 V1b V3 V3b V3c V4f V8 V10 B1 B3 B4 B5 B7 B8 F1 F3 F5 F6 F9 F11 T1 T1a T1u T4b T9 T9b
			T10 T10d T10f T10g T10h T11 T14 T15 T16 P1 P3 P9 S14 S17 S18 N4 O5`,
	"no warning for a function declared noreturn that returns ('noreturn' function does return, function declared 'noreturn' has a 'return' statement)": `
		noreturn: F1 F1e F3 F3e F5 F6 O1; [[noreturn]]: F1 F1e F3 F3e F5 F6 O1; [[_Noreturn]]: F1 F1e F3 F3e F5 F6 O1`,
}

// TestStdAttributes: an attribute in brackets means in every place what it
// means to gcc 13: it is rejected or accepted there, with a warning or
// without one, and it changes the object file or not. testdata/stdattr/gcc13.txt has what gcc does, which
// GASTON_CHECK_GCC=1 compares with the gcc of the host.
func TestStdAttributes(t *testing.T) {
	if checkGcc() {
		requireInterop(t)
		text := stdAttrText(stdAttrGccRows(t))
		if os.Getenv("UPDATE_STDATTR") != "" {
			if err := os.WriteFile(stdAttrFile, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if have, err := os.ReadFile(stdAttrFile); err != nil || string(have) != text {
			t.Fatalf("%s is not what gcc does: %v\n%s", stdAttrFile, err, firstDifference(text, string(have)))
		}
	}
	data, err := os.ReadFile(stdAttrFile)
	if err != nil {
		t.Fatal(err)
	}
	gcc := map[string][]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Fields(line); len(f) == len(stdAttrColumns)+1 && f[0] != "place" {
			gcc[f[0]] = f[1:]
		}
	}
	listed := map[string]string{}
	for _, list := range []map[string]string{stdAttrDiffers, stdAttrWarns} {
		for reason, cells := range list {
			for _, group := range strings.Split(cells, ";") {
				attr, places, _ := strings.Cut(group, ":")
				for _, place := range strings.Fields(places) {
					key := strings.TrimSpace(attr) + " " + place
					if listed[key] != "" {
						t.Errorf("%s is listed twice", key)
					}
					listed[key] = reason
				}
			}
		}
	}
	cc, dir := stdAttrGaston(t), t.TempDir()
	cells := 0
	for pos, p := range stdAttrPositions {
		want := gcc[p.id]
		if want == nil {
			t.Fatalf("%s has no line for %s, or two places have that name", stdAttrFile, p.id)
		}
		delete(gcc, p.id)
		for col, got := range stdAttrRow(cc, dir, pos) {
			cells++
			key := stdAttrColumns[col].name + " " + p.id
			want := stdAttrCell(want[col])
			same := got.meaning() == want.meaning() && got[0] == want[0]
			if same && want[2] == '=' && got[2] == '!' {
				same = false // the two ways of writing it mean the same to gcc
			}
			_, isListed := listed[key]
			delete(listed, key)
			switch brackets, _, _ := stdAttrSources(col, pos); {
			case same && isListed:
				t.Errorf("%s is listed and does not differ: %s", key, got)
			case !same && !isListed:
				t.Errorf("%s: %s, with gcc %s\n%s", key, got, want, strings.TrimPrefix(brackets, stdAttrPrelude))
			}
		}
	}
	for key := range listed {
		t.Errorf("%s is listed and is no cell", key)
	}
	if cells < 3000 {
		t.Errorf("%d cells", cells)
	}
}

// TestStdAttributePrograms: the attributes that change the layout, the
// symbols or the code do in brackets what they do in __attribute__, in a
// program that shows it, and in the places that only the brackets have they
// do what they do with gcc.
func TestStdAttributePrograms(t *testing.T) {
	for _, name := range []string{"brackets", "old"} {
		t.Run(name, func(t *testing.T) {
			checkGccProgram(t, "testdata/stdattr/both.want", "testdata/stdattr/"+name+".c")
		})
	}
	t.Run("places", func(t *testing.T) {
		checkGccProgram(t, "testdata/stdattr/places.want", "testdata/stdattr/places.c")
	})
}

// stdAttrWarningRows are declarations with attributes and the warnings that
// gcc 13 gives for them, each once: for an attribute that says nothing about
// what it stands at, and none where it does.
var stdAttrWarningRows = []struct {
	src  string
	want []string
}{
	{"[[noreturn]] int v;", []string{"standard 'noreturn' attribute can only be applied to functions"}},
	{"[[_Noreturn]] int v;", []string{"standard '_Noreturn' attribute can only be applied to functions"}},
	{"[[gnu::noreturn]] int v;", []string{"'noreturn' attribute ignored"}},
	{"[[gnu::noreturn]] void (*fp)(void);", nil},
	{"[[noreturn]] void (*fp)(void);", []string{"standard 'noreturn' attribute can only be applied to functions"}},
	{"[[gnu::noreturn]] void (**fpp)(void);", []string{"'noreturn' attribute ignored"}},
	{"[[gnu::noreturn]] typedef void ft(void);", []string{"'noreturn' attribute ignored"}},
	{"[[gnu::noreturn]] typedef void (*pft)(void);", nil},
	{"struct s { [[gnu::noreturn]] int m; [[gnu::noreturn]] void (*mf)(void); };", []string{"'noreturn' attribute ignored"}},
	{"void f([[gnu::noreturn]] int p, [[gnu::noreturn]] void (*cb)(void));", []string{"'noreturn' attribute ignored"}},
	{"void f([[noreturn]] void (*cb)(void));", []string{"standard 'noreturn' attribute can only be applied to functions"}},
	{"__attribute__((noreturn)) int v;", []string{"'noreturn' attribute ignored"}},
	{"[[nodiscard]] int v;", []string{"'nodiscard' attribute can only be applied to functions or to structure, union or enumeration types"}},
	{"[[nodiscard]] void f(void);", []string{"'nodiscard' attribute applied to 'f' with void return type"}},
	{"[[nodiscard]] int f(void);", nil},
	{`[[nodiscard("")]] int f(void); [[deprecated(L"x")]] int g(void); [[nodiscard(u8"x")]] int h(void);`, nil},
	{"[[nodiscard]] typedef int t;", []string{"'nodiscard' attribute can only be applied to functions or to structure, union or enumeration types"}},
	{"struct s { int m [[nodiscard]]; };", []string{"'nodiscard' attribute can only be applied to functions or to structure, union or enumeration types"}},
	{"void f(int p [[nodiscard]]);", []string{"'nodiscard' attribute can only be applied to functions or to structure, union or enumeration types"}},
	{"void f(void) { [[nodiscard]] lab: ; goto lab; }", []string{"'nodiscard' attribute can only be applied to functions or to structure, union or enumeration types"}},
	{"enum { A [[nodiscard]], B [[deprecated]], C [[maybe_unused]], D [[fallthrough]] };", []string{"'fallthrough' attribute ignored", "'nodiscard' attribute can only be applied to functions or to structure, union or enumeration types"}},
	{"struct [[nodiscard]] s { int i; }; enum [[nodiscard]] e { A };", nil},
	{"[[fallthrough]] int v;", []string{"'fallthrough' attribute ignored", "'fallthrough' attribute not followed by ';'"}},
	{"int v [[fallthrough]];", []string{"'fallthrough' attribute ignored"}},
	{"int [[fallthrough]] v;", []string{"'fallthrough' attribute ignored"}},
	{"struct [[fallthrough]] s { int i; };", []string{"'fallthrough' attribute ignored"}},
	{"[[fallthrough]];", []string{"'fallthrough' attribute at top level"}},
	{"void f(void) { [[deprecated]] l1: ; [[maybe_unused]] l2: ; [[fallthrough]] l3: ; goto l1; goto l2; goto l3; }", []string{"'deprecated' attribute ignored", "'fallthrough' attribute ignored"}},
	{"int [[deprecated]] v; int * [[maybe_unused]] p; int a[2] [[nodiscard]];", []string{"'deprecated' attribute ignored", "'maybe_unused' attribute ignored", "'nodiscard' attribute ignored"}},
	{"[[gnu::always_inline]] int v;", []string{"'always_inline' attribute ignored"}},
	{"[[gnu::always_inline]] void f(void) {}", []string{"'always_inline' function might not be inlinable"}},
	{"[[gnu::always_inline]] void f(void);", nil},
	{"[[gnu::always_inline]] static inline void f(void) {}", nil},
	{"__attribute__((always_inline)) void f(void); void f(void) {}", []string{"'always_inline' function might not be inlinable"}},
	{"[[gnu::always_inline]] typedef int t;", []string{"'always_inline' attribute ignored"}},
	{"struct s { int m [[gnu::always_inline]]; };", []string{"'always_inline' attribute ignored"}},
	{"void f(int p [[gnu::always_inline]], [[gnu::used]] int q, [[gnu::visibility(\"hidden\")]] int r);", []string{"'always_inline' attribute ignored", "'used' attribute ignored", "'visibility' attribute ignored"}},
	{"[[gnu::gnu_inline]] void f(void);", []string{"'gnu_inline' attribute ignored"}},
	{"__attribute__((gnu_inline)) extern inline void f(void) {}", nil},
	{"[[gnu::used]] extern int v;", []string{"'used' attribute ignored"}},
	{"[[gnu::used]] int v; [[gnu::used]] static int s; [[gnu::used]] typedef int t; [[gnu::used]] void f(void);", nil},
	{"void f(void) { [[gnu::used]] int a; [[gnu::used]] static int b; [[gnu::used]] extern int c; }", []string{"'used' attribute ignored"}},
	{"struct s { int m [[gnu::used]]; };", []string{"'used' attribute ignored"}},
	{"[[gnu::visibility(\"hidden\")]] static int v;", []string{"'visibility' attribute ignored"}},
	{"[[gnu::visibility(\"hidden\")]] static void f(void) {}", []string{"'visibility' attribute ignored"}},
	{"[[gnu::visibility(\"hidden\")]] typedef int t;", []string{"'visibility' attribute ignored"}},
	{"void f(void) { [[gnu::visibility(\"hidden\")]] int a; [[gnu::visibility(\"hidden\")]] extern int b; }", []string{"'visibility' attribute ignored"}},
	{"struct s { int m [[gnu::visibility(\"hidden\")]]; };", []string{"'visibility' attribute ignored"}},
	{"struct [[gnu::visibility(\"hidden\")]] s { int i; };", []string{"'visibility' attribute ignored on types"}},
	{"struct [[gnu::visibility(\"hidden\")]] { int i; } x;", nil},
	{"union [[gnu::visibility(\"hidden\")]] u { int i; }; enum [[gnu::visibility(\"hidden\")]] e { A };", []string{"'visibility' attribute ignored on types"}},
	{"struct [[gnu::visibility(\"hidden\")]] s;", []string{"'visibility' attribute ignored on types"}},
	// behind the "*" of a declarator, in both spellings, and where else the attributes of a type stand
	{"int * [[gnu::visibility(\"hidden\")]] p; int * __attribute__((visibility(\"hidden\"))) q;", []string{"'visibility' attribute ignored on non-class types"}},
	{"int * const __attribute__((visibility(\"hidden\"))) p = 0;", []string{"'visibility' attribute ignored on non-class types"}},
	{"int * __attribute__((unused)) __attribute__((visibility(\"hidden\"))) p, * __attribute__((unused, visibility(\"hidden\"))) q;", []string{"'visibility' attribute ignored on non-class types"}},
	{"int * __attribute__((visibility(\"hidden\"))) f(void) { return 0; }", []string{"'visibility' attribute ignored on non-class types"}},
	{"int (* __attribute__((visibility(\"hidden\"))) fp)(void); void g(int * __attribute__((visibility(\"hidden\"))) p);", []string{"'visibility' attribute ignored on non-class types"}},
	{"struct s { int * __attribute__((visibility(\"hidden\"))) m; }; typedef int * __attribute__((visibility(\"hidden\"))) tp;", []string{"'visibility' attribute ignored on non-class types"}},
	{"unsigned long z = sizeof(int * __attribute__((visibility(\"hidden\")))), y = sizeof(int * [[gnu::visibility(\"hidden\")]]);", []string{"'visibility' attribute ignored on non-class types"}},
	{"int [[gnu::visibility(\"hidden\")]] v, a[3] [[gnu::visibility(\"hidden\")]], f(void) [[gnu::visibility(\"hidden\")]];", []string{"'visibility' attribute ignored on non-class types"}},
	{"int __attribute__((visibility(\"hidden\"))) * p;", nil}, // in front of the "*" it is the declaration's
	{"[[gnu::packed]] int v;", []string{"'packed' attribute ignored"}},
	{"int v [[gnu::packed]];", []string{"'packed' attribute ignored"}},
	{"int [[gnu::packed]] v;", []string{"'packed' attribute ignored for type 'int'"}},
	{"void f(int p [[gnu::packed]]);", []string{"'packed' attribute ignored"}},
	{"[[gnu::packed]] typedef int t;", []string{"'packed' attribute ignored"}},
	{"[[gnu::packed]] struct s { char c; int i; } x;", []string{"'packed' attribute ignored"}},
	{"[[gnu::packed]] enum e { A } x;", []string{"'packed' attribute ignored"}},
	{"struct s { char c; [[gnu::packed]] int i; int j [[gnu::packed]]; };", nil},
	{"__attribute__((packed)) int v; int w __attribute__((packed));", []string{"'packed' attribute ignored"}},
	{"struct s { char c; int i; } __attribute__((packed)) x; enum { A } __attribute__((packed)) y;", nil},
	{"__attribute__((packed)) struct s { char c; int i; } x;", []string{"'packed' attribute ignored"}},
	{"void cl(int *); [[gnu::cleanup(cl)]] extern int v;", nil},
	{"void cl(int *); [[gnu::cleanup(cl)]] int v;", []string{"'cleanup' attribute ignored"}},
	{"void cl(int *); __attribute__((cleanup(cl))) extern int v;", nil},
	{"struct s { int i; }; struct [[gnu::unused]] s;", []string{"type attributes ignored after type is already defined"}},
	{"struct s { int i; }; struct [[deprecated]] s;", []string{"type attributes ignored after type is already defined"}},
	{"enum e { A }; enum [[gnu::packed]] e;", []string{"type attributes ignored after type is already defined"}},
	{"struct s { int i; }; struct s [[gnu::unused]] x;", []string{"ignoring attributes applied to 'struct s' after definition"}},
	{"typedef struct { int i; } [[gnu::unused]] t;", []string{"ignoring attributes applied to 'struct <anonymous>' after definition"}},
	{"union u { int i; }; union u [[gnu::aligned(8)]] x;", []string{"ignoring attributes applied to 'union u' after definition"}},
	{"enum e { A } [[gnu::aligned(8)]] x;", []string{"ignoring attributes applied to 'enum e' after definition"}},
	{"struct s { int i; } [[gnu::aligned(8)]] x;", []string{"ignoring attributes applied to 'struct s' after definition"}},
	{"[[deprecated]] struct s { int i; };", []string{"empty declaration"}},
	{"[[]] struct s { int i; };", []string{"empty declaration"}},
	{"[[gnu::unused]] int;", []string{"empty declaration"}},
	{"[[gnu::section(\"x\")]] struct s { int i; };", []string{"empty declaration"}},
	{"enum e { A, B } [[gnu::mode(DI)]];", []string{"useless type name in empty declaration"}},
	{"[[gnu::nonexistent]] int v;", []string{"'gnu::nonexistent' scoped attribute directive ignored"}},
	{"[[gnu::__nonexistent__(1)]] int v;", []string{"'gnu::nonexistent' scoped attribute directive ignored"}},
	{"[[foo::bar]] int v;", []string{"'foo::bar' scoped attribute directive ignored"}},
	{"[[foo]] int v;", []string{"'foo' attribute ignored"}},
	{"[[gnu::weak]] extern inline void f(void) {}", []string{"inline function 'f' declared weak"}},
	{"__attribute__((weak)) extern inline void f(void) {}", []string{"inline function 'f' declared weak"}},
	{"int t(void); [[gnu::alias(\"t\")]] int f(void) { return 0; }", []string{"'alias' attribute ignored because function is defined"}},
	{"int t; void f(void) { [[gnu::alias(\"t\")]] extern int v; }", []string{"'alias' attribute ignored"}},
	{"int [[gnu::packed]] v; struct s { int i; } [[gnu::packed]] x; enum e { A }; enum e [[gnu::packed]] y; void [[gnu::packed]] f(void); unsigned long [[gnu::packed]] u; const char [[gnu::packed]] *p; volatile int [[gnu::packed]] w;", []string{"'packed' attribute ignored for type 'char'", "'packed' attribute ignored for type 'enum e'", "'packed' attribute ignored for type 'int'", "'packed' attribute ignored for type 'long unsigned int'", "'packed' attribute ignored for type 'struct s'", "'packed' attribute ignored for type 'void'"}},
	{"[[gnu::unused]] static int;", []string{"empty declaration"}},
	{"[[gnu::unused]] const struct s { int i; };", []string{"empty declaration"}},
}

// TestStdAttributeWarnings: gcc's warnings for an attribute that is ignored
// where it stands, in its words, for the attributes in brackets and, where
// both ways of writing one share the function, for __attribute__.
func TestStdAttributeWarnings(t *testing.T) {
	gaston, dir := stdAttrGaston(t), t.TempDir()
	var gcc stdAttrCompiler
	if checkGcc() {
		requireInterop(t)
		gcc = stdAttrGcc(t)
	}
	for _, r := range stdAttrWarningRows {
		want := slices.Clone(r.want)
		slices.Sort(want)
		for name, cc := range map[string]stdAttrCompiler{"gaston": gaston, "gcc": gcc} {
			if cc == nil {
				continue
			}
			obj, got := cc(dir, r.src+"\n")
			slices.Sort(got)
			if got = slices.Compact(got); obj == nil || !slices.Equal(got, want) {
				t.Errorf("%s: %s: accepted %v, warnings %q, want %q", r.src, name, obj != nil, got, want)
			}
		}
	}
}
