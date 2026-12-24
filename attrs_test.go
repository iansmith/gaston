package main

import (
	"debug/elf"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// parseAttrs parses src and returns the program node and the error count.
func parseAttrs(src string) (*Node, *lexer) {
	l := newLexer(src, "attrs.c")
	yyParse(l)
	return l.result, l
}

// TestAttrSpellings runs the whole attribute table through both spellings, in
// each position of a declaration.
func TestAttrSpellings(t *testing.T) {
	tests := map[string]struct {
		arg   string
		check func(n *Node, s *SymbolAttrs) bool
	}{
		"weak":       {"", func(n *Node, s *SymbolAttrs) bool { return n.IsWeak && s.Weak }},
		"alias":      {`("target")`, func(n *Node, s *SymbolAttrs) bool { return n.AliasTarget == "target" }},
		"section":    {`(".sec" "tion")`, func(n *Node, s *SymbolAttrs) bool { return n.SectionName == ".section" }},
		"visibility": {`("hidden")`, func(n *Node, s *SymbolAttrs) bool { return s.Visibility == uint8(elf.STV_HIDDEN) }},
		"aligned":    {"(32)", func(n *Node, s *SymbolAttrs) bool { return n.Align == 32 }},

		"constructor":            {"(101)", func(n *Node, s *SymbolAttrs) bool { return s.InitArray == ".init_array.00101" }},
		"gnu_inline":             {"", func(n *Node, s *SymbolAttrs) bool { return s.GNUInline }},
		"returns_twice":          {"", func(n *Node, s *SymbolAttrs) bool { return s.ReturnsTwice }},
		"no_instrument_function": {"", func(n *Node, s *SymbolAttrs) bool { return s.NoInstrument }},
		"destructor":             {"(0x10)", func(n *Node, s *SymbolAttrs) bool { return s.FiniArray == ".fini_array.00016" }},
		"used":                   {"", func(n *Node, s *SymbolAttrs) bool { return s.Used }},
		"always_inline":          {"", func(n *Node, s *SymbolAttrs) bool { return s.AlwaysInline }},
	}
	decls := []string{
		"%s extern int sym;", "extern %s int sym;", "extern int %s sym;", "extern int sym %s;",
		"%s int sym(int);", "int %s sym(int);", "int sym(int) %s;", "extern int *%s sym(int);",
		"extern __typeof(sym0) %s sym;", "extern int (*sym)(int) %s;", "extern int other, sym %s;",
	}
	for name := range attrKinds {
		if name == "packed" || name == "cleanup" {
			continue // belongs to types, below, or to automatic variables: cleanup_test.go
		}
		tt, ok := tests[name]
		if !ok {
			t.Errorf("attribute %s has no test", name)
			continue
		}
		for _, spelling := range []string{name, "__" + name + "__"} {
			for _, form := range []string{
				"__attribute__((%s))", "__attribute__ (( %s ))", "__attribute((unused, %s))",
				"__attribute__((__format__(printf,1,2), %s, unknown))", "__attribute__((unused)) __attribute__((%s))",
			} {
				attr := fmt.Sprintf(form, spelling+tt.arg)
				for _, decl := range decls {
					if (strings.HasSuffix(name, "structor") || strings.HasSuffix(name, "_inline") || name == "returns_twice" || name == "no_instrument_function" || name == "used") && !strings.Contains(decl, "sym(int)") {
						continue // for functions only, or recorded for those only
					}
					src := "int sym0;\n" + fmt.Sprintf(decl, attr)
					prog, l := parseAttrs(src)
					if l.errors > 0 {
						t.Errorf("%s: %s", src, l.firstError)
						continue
					}
					n := prog.Children[len(prog.Children)-1]
					s := l.symAttrs["sym"]
					if s == nil {
						s = &SymbolAttrs{}
					}
					if n.Name != "sym" || !tt.check(n, s) {
						t.Errorf("%s: attribute not applied", src)
					}
					if o := prog.Children[len(prog.Children)-2]; o.Name == "other" && tt.check(o, s) && name != "visibility" {
						t.Errorf("%s: also applied to the other declarator", src)
					}
				}
			}
		}
	}
	for _, src := range []string{
		"struct __attribute__((%s)) s { char c; long l; };",
		"struct s __attribute__((%s)) { char c; long l; };",
		"struct s { char c; long l; } __attribute__((%s));",
		"typedef struct { char c; long l; } __attribute__((%s)) s;",
	} {
		for _, spelling := range []string{"packed", "__packed__"} {
			prog, l := parseAttrs(fmt.Sprintf(src, spelling))
			if l.errors > 0 || !prog.Children[0].IsPacked {
				t.Errorf(src+": not packed (%s)", spelling, l.firstError)
			}
		}
	}
}

// TestAttrAfterTypeAttribute: "packed", a struct's "aligned" and "mode" reach
// the grammar as tokens. An attribute after one of them belongs to what the
// token followed: the one declarator, or the specifiers and so all of them.
func TestAttrAfterTypeAttribute(t *testing.T) {
	for _, tt := range []struct {
		src        string
		weak, both bool // the first declarator is weak, the second as well
	}{
		{"int first __attribute__((packed)) __attribute__((weak)), second;", true, false},
		{"int first __attribute__((mode(QI))) __attribute__((weak)), second;", true, false},
		{"int first __attribute__((mode(QI))) __attribute__((unused)) __attribute__((weak)), second;", true, false},
		{"int __attribute__((mode(QI))) __attribute__((weak)) first, second;", true, true},
		{"int first, second __attribute__((mode(QI))) __attribute__((weak));", false, false},
	} {
		prog, l := parseAttrs(tt.src)
		if l.errors > 0 || len(prog.Children) != 2 {
			t.Errorf("%s: %s", tt.src, l.firstError)
			continue
		}
		first, second := prog.Children[0], prog.Children[1]
		if first.IsWeak != tt.weak || second.IsWeak != (tt.both || !tt.weak) {
			t.Errorf("%s: weak %v and %v", tt.src, first.IsWeak, second.IsWeak)
		}
	}
}

// TestAttrErrors: a recognised attribute that cannot be honoured is an error,
// never dropped.
func TestAttrErrors(t *testing.T) {
	for _, src := range []string{
		"typedef int t __attribute__((section(\"a\")));",
		"_Alignas(8) typedef int t;",
		"typedef int t __attribute__((aligned(8))); t a[2];",
		"typedef struct { char c[12]; } t __attribute__((aligned(8))); t a[2];",
		"struct s { int x __attribute__((weak)); };",
		"void f(int x __attribute__((aligned(8))));",
		"void f(void) { int x __attribute__((weak)); }",
		"void f(void) { static int x __attribute__((section(\"a\"))); }",
		"void f(void) { typedef int t __attribute__((section(\"a\"))); }",
		"int x __attribute__((aligned(3)));",
		"int x __attribute__((aligned(-8)));",
		"int x __attribute__((aligned(1 << 29)));",
		"int x __attribute__((aligned(8.0)));",
		"int n; int x __attribute__((aligned(n)));",
		"int x __attribute__((aligned(int)));",
		"int x __attribute__((aligned(16, 8)));",
		"int x __attribute__((aligned(16) weak));",
		"int x __attribute__((visibility(\"secret\")));",
		"int x __attribute__((section));",
		"int x __attribute__((alias(y)));",
		"int x __attribute__((weak(1)));",
		"int x __attribute__((constructor));",
		"void f(void) __attribute__((constructor(65536)));",
		"void f(void) __attribute__((constructor(-1)));",
		"int n; void f(void) __attribute__((constructor(n)));",
		// Not implemented, and not to be ignored: unsupportedAttrs.
		"typedef int v4 __attribute__((vector_size(16)));",
		"typedef int v4 __attribute__((__vector_size__(16)));",
		"typedef int v4 __attribute__((mode(V4SI)));",
		"struct s { int a; } __attribute__((scalar_storage_order(\"big-endian\")));",
		"union u { int *p; long *q; } __attribute__((transparent_union));",
	} {
		if _, l := parseAttrs(src); l.errors != 1 {
			t.Errorf("%s: %d errors, want 1 (%s)", src, l.errors, l.firstError)
		}
	}
	// In the source below each token is on a line of its own, for the position.
	src := "int n, x\n__attribute__\n(\n(\nunused\n,\n# 70 \"b.c\"\naligned\n(\n8\n+\nn\n)\n)\n)\n;\n"
	if _, l := parseAttrs(src); l.errors != 1 || l.line != 79 {
		t.Errorf("%s: %d errors, ends on line %d", src, l.errors, l.line)
	}
	// Macros put line markers inside the attribute.
	pp := newPreprocessor(nil, nil)
	pp.lineMarkers = true
	text, err := pp.Preprocess("#define ATTR(a, b) __attribute__((a, \\\n b(\\\n NAME \"b\" \\\n NAME)))\n"+
		"#define NAME \"a\"\n#define PRIO 100 + \\\n 1\n#define FIRST __attribute__((constructor(PRIO)))\n"+
		"#define LIST(a) __attribute__ \\\n (a)\n#define ALIGN(n) \\\n (n)\n"+
		"void f(void) ATTR(weak, section) FIRST LIST((__noreturn__));\nint x LIST((aligned ALIGN(8), weak));\n", "test.c")
	if err != nil {
		t.Fatal(err)
	}
	prog, l := parseAttrs(text)
	if s := l.symAttrs["f"]; l.errors > 0 || !prog.Children[0].IsWeak || s.Section != "aba" || s.InitArray != ".init_array.00101" ||
		prog.Children[1].Align != 8 || !prog.Children[1].IsWeak {
		t.Errorf("%s\n%s: %+v", text, l.firstError, s)
	}
	// An argument that spells an attribute, and types' visibility, are fine.
	for _, src := range []string{
		"int x __attribute__((section(\"weak\")));",
		"int y; extern int x __attribute__((alias(\"packed\")));",
		"struct __attribute__((visibility(\"hidden\"))) s { int x; };",
		"void f(void) __attribute__((noreturn)) ; void f(void) { int x; { int y; } }",
	} {
		prog, l := parseAttrs(src)
		if l.errors > 0 {
			t.Errorf("%s: %s", src, l.firstError)
		} else if n := prog.Children[len(prog.Children)-1]; n.IsWeak || n.IsPacked {
			t.Errorf("%s: argument taken for an attribute", src)
		}
		if len(l.scope.scopes) != 1 || len(l.frames) != 0 {
			t.Errorf("%s: %d braces left open", src, len(l.scope.scopes)-1)
		}
	}
}

// symbolAttrs lists name, binding, visibility and kind of section of the
// non-local symbols of an object.
func symbolAttrs(t *testing.T, obj string) []string {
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
	var out []string
	for _, s := range syms {
		if elf.ST_BIND(s.Info) == elf.STB_LOCAL {
			continue
		}
		def := "defined"
		if s.Section == elf.SHN_UNDEF {
			def = "undefined"
		}
		out = append(out, fmt.Sprint(s.Name, " ", elf.ST_BIND(s.Info), " ", elf.ST_VISIBILITY(s.Other), " ", def))
	}
	sort.Strings(out)
	return out
}

// TestAttrSymbols compares binding and visibility with the reference list, and
// the list with gcc where there is one.
func TestAttrSymbols(t *testing.T) {
	const src = "testdata/attrs/symbols.c"
	want := strings.Split(strings.TrimSpace(`
alias_fun STB_WEAK STV_DEFAULT defined
alias_hidden STB_GLOBAL STV_HIDDEN defined
alias_obj STB_WEAK STV_DEFAULT defined
alias_static STB_WEAK STV_DEFAULT defined
alias_strong STB_GLOBAL STV_DEFAULT defined
decl_hidden STB_GLOBAL STV_HIDDEN defined
fifth STB_WEAK STV_DEFAULT undefined
first STB_WEAK STV_DEFAULT defined
fourth STB_WEAK STV_DEFAULT defined
late_weak STB_WEAK STV_DEFAULT defined
list_prefix STB_WEAK STV_HIDDEN defined
macros STB_WEAK STV_HIDDEN defined
obj STB_GLOBAL STV_DEFAULT defined
proto_suffix STB_WEAK STV_HIDDEN defined
run_middle STB_WEAK STV_PROTECTED defined
second STB_GLOBAL STV_DEFAULT defined
sixth STB_WEAK STV_DEFAULT undefined
third STB_GLOBAL STV_DEFAULT defined
two_a STB_GLOBAL STV_HIDDEN defined
two_b STB_GLOBAL STV_HIDDEN defined
undef_a STB_WEAK STV_HIDDEN undefined
undef_array STB_WEAK STV_HIDDEN undefined
undef_b STB_WEAK STV_HIDDEN undefined
undef_fun STB_WEAK STV_DEFAULT undefined
undef_hidden STB_GLOBAL STV_HIDDEN undefined
undef_local STB_WEAK STV_DEFAULT undefined
use STB_GLOBAL STV_DEFAULT defined`), "\n")
	dir := t.TempDir()
	obj := filepath.Join(dir, "gaston.o")
	if err := compileObjPath(src, obj, nil); err != nil {
		t.Fatal(err)
	}
	if got := symbolAttrs(t, obj); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if gcc, err := exec.LookPath("gcc"); err == nil {
		ref := filepath.Join(dir, "gcc.o")
		if out, err := exec.Command(gcc, "-w", "-O0", "-c", "-o", ref, src).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
		if got := symbolAttrs(t, ref); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("gcc disagrees with the reference list:\n%s", strings.Join(got, "\n"))
		}
	}
}

// TestAttrBlockScopeTag: a block-scope definition is recognised behind an
// attribute between the tag and the braces.
func TestAttrBlockScopeTag(t *testing.T) {
	prog, l := parseAttrs(`struct s { int a; };
int f(void) { struct s __attribute__((packed)) { char c; long b; }; struct s x; return sizeof x; }`)
	if l.errors > 0 {
		t.Fatal(l.firstError)
	}
	body := prog.Children[1].Children[0]
	if def := body.Children[0]; def.Kind != KindStructDef || def.Name == "s" || !def.IsPacked {
		t.Errorf("inner definition: kind %v, name %q, packed %v", def.Kind, def.Name, def.IsPacked)
	}
}
