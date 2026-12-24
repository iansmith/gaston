package main

import (
	"cmp"
	"debug/elf"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestOnDemandFunctions: a static function that is declared inline is
// compiled only if something that is compiled refers to it. The file calls a
// function that does not exist in every one that is not, and gcc links it
// too.
func TestOnDemandFunctions(t *testing.T) {
	checkGccProgram(t, "testdata/ondemand.want", "testdata/ondemand.c")
}

// TestOnDemandSymbols: which of the functions of testdata/ondemand.c the
// object defines, the ones that nothing in the program can observe among
// them, and that they are in the order of the file.
func TestOnDemandSymbols(t *testing.T) {
	got := definedFunctions(t, "testdata/ondemand.c")
	// What gcc 13 -O0 defines, by "nm -n" of its object, and always_called,
	// which gcc inlines whatever the level.
	want := []string{"note", "called", "called_twice", "from_inline", "calls_inline", "in_initializer",
		"in_static_initializer", "in_table_a", "in_table_b", "in_literal", "address_taken", "in_local_static",
		"through_star", "in_conditional", "alias_name", "alias_target", "alias_of_symbol", "ondemand_symbol",
		"recursive", "always_called", "from_plain_static", "plain_static", "counted", "passed", "call",
		"returned", "give", "assigned", "kept", "from_unused_static", "unused_static", "reached", "defined_below",
		"main"}
	if !slices.Equal(got, want) {
		t.Errorf("the object defines\n%v, want\n%v", got, want)
	}
}

// TestOnDemandConstructor: a constructor or a destructor is referred to by
// the array that the C library runs.
func TestOnDemandConstructor(t *testing.T) {
	src := filepath.Join(t.TempDir(), "t.c")
	text := "static inline __attribute__((constructor)) void first(void) {}\n" +
		"static inline void unused(void) {}\n" +
		"static inline __attribute__((destructor)) void last(void) {}\n"
	if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := definedFunctions(t, src), []string{"first", "last"}; !slices.Equal(got, want) {
		t.Errorf("the object defines %v, want %v", got, want)
	}
}

// definedFunctions compiles src and lists the functions that the object
// defines, by address and then by name.
func definedFunctions(t *testing.T, src string) []string {
	t.Helper()
	obj := filepath.Join(t.TempDir(), "t.o")
	if errs := compileUnit(muslUnit{src: src}, sweepOptions{}, obj); errs != "" {
		t.Fatal(errs)
	}
	f, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	var fns []elf.Symbol
	for _, sym := range syms {
		if elf.ST_TYPE(sym.Info) == elf.STT_FUNC && sym.Section != elf.SHN_UNDEF {
			fns = append(fns, sym)
		}
	}
	slices.SortFunc(fns, func(a, b elf.Symbol) int {
		return cmp.Or(cmp.Compare(a.Value, b.Value), cmp.Compare(a.Name, b.Name))
	})
	var names []string
	for _, f := range fns {
		names = append(names, f.Name)
	}
	return names
}

// TestOnDemandAttributesElsewhere: "used" and "always_inline" say something
// to gaston on a function of the file only. Anywhere else they are accepted
// and change nothing, as every attribute is that gaston does not act on.
func TestOnDemandAttributesElsewhere(t *testing.T) {
	for _, src := range []string{
		"static const char id[] __attribute__((used)) = \"version\";",
		"void f(void) { static const char id[] __attribute__((used)) = \"version\"; }",
		"void f(void) { int x __attribute__((used)) = 1; }",
		"struct s { int x __attribute__((used)); };",
		"void f(int x __attribute__((used)));",
		"typedef int t __attribute__((used));",
		"typedef void fn(void) __attribute__((always_inline));",
		"void (*p)(void) __attribute__((always_inline));",
		"void (__attribute__((always_inline)) *p)(void);",
		"void f(void) { extern void g(void) __attribute__((always_inline, used)); g(); }",
		"__attribute__((used)) int x, y;",
	} {
		if _, l := parseAttrs(src); l.errors > 0 {
			t.Errorf("%s: %s", src, l.firstError)
		}
	}
	for _, src := range []string{"static void f(void) __attribute__((used(1)));", "static void f(void) __attribute__((always_inline(1)));"} {
		if _, l := parseAttrs(src); l.errors == 0 {
			t.Errorf("%s: accepted", src)
		}
	}
}

// TestOnDemandErrors: a function that is not compiled is still checked. Every
// constraint that gcc 13 diagnoses in an unused static inline function is
// reported before code generation, so it is reported there too; the forms
// here are the ones whose message code generation also has (layoutError), and
// the rest of what a body can get wrong. What does go unreported is an error
// that only code generation has, and those are all of the kind "gaston does
// not provide this", which gcc accepts: an _Atomic object that needs
// libatomic's locks.
func TestOnDemandErrors(t *testing.T) {
	var rejected []rejectedProgram
	for _, p := range []rejectedProgram{
		{"struct s; STORAGE void f(void) { struct s x; }", "variable 'x' has incomplete type"},
		{"struct s; STORAGE void f(void) { static struct s x; }", "variable 'x' has incomplete type"},
		{"struct s; STORAGE void f(void) { struct s a[3]; }", "elements of incomplete type"},
		{"struct s; STORAGE void f(int n) { struct s a[n]; }", "elements of incomplete type"},
		{"STORAGE void f(void) { int a[]; }", ""},
		{"STORAGE void f(void) { void v; }", ""},
		{"struct s; STORAGE int f(void) { return sizeof(struct s); }", "sizeof of an incomplete type"},
		{"struct s; STORAGE int f(void) { return _Alignof(struct s); }", ""},
		{"extern int a[]; STORAGE int f(void) { return sizeof a; }", ""},
		{"struct s; STORAGE void f(struct s *p) { p++; }", ""},
		{"struct s; STORAGE void *f(struct s *p) { return p + 1; }", ""},
		{"struct s; STORAGE long f(struct s *p, struct s *q) { return p - q; }", ""},
		{"struct s; STORAGE void f(struct s *p, struct s *q) { *p = *q; }", ""},
		{"struct s; STORAGE void f(struct s *p) { struct s x = *p; }", ""},
		{"struct s; struct s g(void); STORAGE void f(void) { g(); }", ""},
		{"struct s; STORAGE void f(struct s x) { }", ""},
		{"struct s; STORAGE struct s f(void) { }", ""},
		{"struct s; STORAGE void f(void) { (void)(struct s){0}; }", ""},
		{"struct t { int a; }; STORAGE void f(void) { struct t x; x = 5; }", "assignment of a non-struct value to a struct"},
		{"struct t { int a; }; STORAGE void f(void) { struct t x = 5; }", "cannot have a scalar initializer"},
		{"struct t { int a; }; STORAGE struct t f(void) { return 5; }", ""},
		{"struct t { int a; }; void g(struct t); STORAGE void f(void) { g(5); }", ""},
		{"struct t { int a; }; STORAGE int f(struct t *p) { return p->b; }", ""},
		{"struct t { const int a; }; STORAGE void f(struct t *p, struct t *q) { *p = *q; }", ""},
		{"STORAGE void f(void) { break; }", "break statement not within loop or switch"},
		{"STORAGE void f(void) { continue; }", ""},
		{"STORAGE void f(void) { goto nowhere; }", ""},
		{"STORAGE void f(int c) { switch (c) { case 1: case 1: ; } }", ""},
		{"STORAGE void f(int a) { (a + 1) = 2; }", ""},
		{"STORAGE void f(void) { const int c = 1; c = 2; }", ""},
		{"STORAGE int f(void) { return undeclared; }", ""},
		{"STORAGE void f(int n) { static int a[n]; }", "is not constant"},
		{"STORAGE void f(void) { __asm__(\"brk 0\"); }", ""},
	} {
		for _, storage := range []string{"static", "static inline", "static __attribute__((always_inline))"} {
			rejected = append(rejected, rejectedProgram{strings.Replace(p.src, "STORAGE", storage, 1), p.want})
		}
	}
	checkRejected(t, rejected)

	const libatomic = "struct big { long a[4]; }; STORAGE void f(_Atomic struct big *p, struct big v) { *p = v; }"
	const want = "needs the locks of libatomic"
	if got := compileErrorAll(t, strings.Replace(libatomic, "STORAGE", "static", 1)); !strings.Contains(got, want) {
		t.Errorf("static: got %q, want %q", got, want)
	}
	inline := strings.Replace(libatomic, "STORAGE", "static inline", 1)
	if got := compileErrorAll(t, inline); got != "" {
		t.Errorf("static inline, unused: %s", got)
	}
	// A use brings the error back.
	if got := compileErrorAll(t, inline+" void g(_Atomic struct big *p, struct big v) { f(p, v); }"); !strings.Contains(got, want) {
		t.Errorf("static inline, used: got %q, want %q", got, want)
	}
}
