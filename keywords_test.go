package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// The words that gaston takes for a name where GCC does not.
var gastonTakesAsName = map[string]string{}

func init() {
	for reason, words := range map[string]string{
		"_Bool is a type name that gaston declares itself, and a declaration may redeclare a type name": "_Bool",
		"a type that gaston does not have; glibc-like headers may typedef the name for a compiler " +
			"that says it is GCC 4.2": "_Float16 _Float32 _Float64 _Float128 _Float32x _Float64x",
		"decimal types, which gaston does not have":                                   "_Decimal32 _Decimal64 _Decimal128",
		"gaston has no local labels":                                                  "__label__",
		"a macro with arguments in gaston, or a name it knows only when it is called": "__builtin_offsetof __builtin_choose_expr",
		"a variable that gaston declares in a function, not a keyword":                "__func__ __FUNCTION__ __PRETTY_FUNCTION__",
	} {
		for _, w := range strings.Fields(words) {
			gastonTakesAsName[w] = reason
		}
	}
}

// compilesIn reports whether src compiles with -std=std.
func compilesIn(t *testing.T, std, src string) bool {
	t.Helper()
	defer func(old cStandard) { cStd = old }(cStd)
	var err error
	if cStd, err = parseCStandard(std); err != nil {
		t.Fatal(err)
	}
	ok := false
	quietly(t, func() error { err := compileSource(t, src); ok = err == nil; return err })
	return ok
}

// Every word that can be a keyword is a name, or not, where it is with GCC 13.
func TestKeywordsOfEachStandard(t *testing.T) {
	data, err := os.ReadFile("testdata/gcckeywords/words.txt")
	if err != nil {
		t.Fatal(err)
	}
	var modes []string
	words := 0
	differs := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] == "#" {
			continue
		}
		if modes == nil {
			modes = fields[1:]
			continue
		}
		word := fields[0]
		words++
		for i, std := range modes {
			want := fields[i+1] == "ok"
			got := compilesIn(t, std, "int "+word+" = 7;\nint main(void) { return "+word+" != 7; }")
			if _, listed := gastonTakesAsName[word]; listed && got && !want {
				differs[word] = true
			} else if got != want {
				t.Errorf("-std=%s: int %s = 7 compiles: %v, with gcc %v", std, word, got, want)
			}
		}
	}
	if words < 67 || !slices.Contains(modes, "c2x") {
		t.Fatalf("%d words in modes %v", words, modes)
	}
	for word := range gastonTakesAsName {
		if !differs[word] {
			t.Errorf("%s is listed and does not differ", word)
		}
	}
}

// Where a word is a keyword it does what it says, and the headers supply the
// spellings of C23 before C23.
func TestKeywordsAndHeaders(t *testing.T) {
	const assert = "#include <assert.h>\n"
	const align = "#include <stdalign.h>\nalignas(16) int a;\nint n = alignof(int);\n"
	for _, c := range []struct {
		std, src string
		ok       bool
	}{
		{"gnu17", "static_assert(1, \"\"); int main(void) { return 0; }", false},
		{"gnu17", assert + "static_assert(1, \"\"); int main(void) { return 0; }", true},
		{"c11", assert + "static_assert(0, \"no\"); int main(void) { return 0; }", false},
		// Before C11 the header leaves the name to the program.
		{"c99", assert + "int static_assert = 7; int main(void) { return static_assert != 7; }", true},
		{"c2x", "static_assert(1, \"\"); alignas(16) int a; int n = alignof(int); thread_local int t; int main(void) { return 0; }", true},
		{"c2x", assert + "static_assert(1, \"\"); int main(void) { return 0; }", true},
		{"c99", align + "int main(void) { return 0; }", true},
		{"gnu17", "typeof(1) x; int main(void) { asm(\"\"); return x; }", true},
		{"c2x", "typeof(1) x; int main(void) { return x; }", true},
		{"c89", "__typeof__(1) x; __inline__ static int f(int *__restrict__ p) { return *p; }\nint main(void) { return f(&x); }", true},
		{"c99", "static inline int f(int *restrict p) { return *p; }\nint main(void) { int x = 0; return f(&x); }", true},
		{"c2x", "#include <stdbool.h>\nbool b = true; int main(void) { return !b; }", true},
		{"c2x", "int *p = nullptr; int main(void) { return 0; }", false},
	} {
		if got := compilesIn(t, c.std, c.src); got != c.ok {
			t.Errorf("-std=%s: compiles: %v, want %v\n%s", c.std, got, c.ok, c.src)
		}
	}
}

// The built-in headers use no word that is a keyword in only some standards.
func TestBuiltinHeadersInEveryStandard(t *testing.T) {
	var names []string
	for name := range builtinHeaders {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		src := "#include <" + name + ">\nint main(void) { return 0; }"
		if !compilesIn(t, "gnu17", src) {
			continue // not by itself in any standard
		}
		for _, std := range []string{"c89", "gnu89", "c99", "c11", "c2x", "gnu2x"} {
			if !compilesIn(t, std, src) {
				t.Errorf("-std=%s: <%s> does not compile", std, name)
			}
		}
	}
}
