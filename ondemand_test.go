package main

import (
	"cmp"
	"debug/elf"
	"os"
	"path/filepath"
	"slices"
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
