package main

import (
	"debug/elf"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
		"noreturn":               {"", func(n *Node, s *SymbolAttrs) bool { return s.NoReturn }},
		"target":                 {`("+crc")`, func(n *Node, s *SymbolAttrs) bool { return n.Target != nil && armFeaturesOf(n.Target).with("crc") }},
	}
	decls := []string{
		"%s extern int sym;", "extern %s int sym;", "extern int %s sym;", "extern int sym %s;",
		"%s int sym(int);", "int %s sym(int);", "int sym(int) %s;", "extern int *%s sym(int);",
		"extern __typeof(sym0) %s sym;", "extern int (*sym)(int) %s;", "extern int other, sym %s;",
	}
	for name := range attrKinds {
		if name == "packed" || name == "cleanup" || name == "copy" || name == "transparent_union" {
			continue // belongs to types, below, to automatic variables: cleanup_test.go, or has a test of its own: TestCopyAttribute, transparentunion_test.go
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
					if (strings.HasSuffix(name, "structor") || strings.HasSuffix(name, "_inline") || name == "returns_twice" || name == "no_instrument_function" || name == "used" || name == "noreturn" || name == "target") && !strings.Contains(decl, "sym(int)") {
						continue // for functions only, or recorded for those only
					}
					if name == "visibility" || name == "aligned" {
						// Behind the "*" it would be the pointer type's, where a
						// visibility says nothing and an alignment is not that of
						// what is declared: TestAttrPointerVisibility,
						// TestAttrPointerType.
						decl = strings.Replace(decl, "*%s", "%s *", 1)
					}
					if name == "gnu_inline" {
						decl = "inline " + decl // ignored in a declaration that does not say so: TestGNUInlineDeclarations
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

// TestAttrPointerVisibility: a visibility behind the "*" of a declarator, in
// either spelling, is the pointer type's and leaves what is declared as it was.
// In front of the "*" and behind the name it is the declaration's.
func TestAttrPointerVisibility(t *testing.T) {
	for _, tt := range []struct {
		src    string
		hidden bool
	}{
		{`int * __attribute__((visibility("hidden"))) sym;`, false},
		{`int * [[gnu::visibility("hidden")]] sym;`, false},
		{`int * const __attribute__((visibility("hidden"))) sym = 0;`, false},
		{`int * __attribute__((unused)) __attribute__((visibility("hidden"))) sym;`, false},
		{`int * __attribute__((unused, visibility("hidden"))) sym;`, false},
		{`int ** __attribute__((visibility("hidden"))) * sym;`, false},
		{`int (* __attribute__((visibility("hidden"))) sym)(void);`, false},
		{`extern int * __attribute__((visibility("hidden"))) sym(int);`, false},
		{`int other, * __attribute__((visibility("hidden"))) sym;`, false},
		{`int * __attribute__((visibility("hidden"))) other, sym;`, false},
		{`int __attribute__((visibility("hidden"))) * sym;`, true},
		{`int * sym __attribute__((visibility("hidden")));`, true},
		{`int * __attribute__((visibility("hidden"))) other, sym __attribute__((visibility("hidden")));`, true},
		{`extern int * __attribute__((weak)) __attribute__((visibility("hidden"))) sym(int);`, false},
	} {
		_, l := parseAttrs(tt.src)
		if l.errors > 0 {
			t.Errorf("%s: %s", tt.src, l.firstError)
			continue
		}
		s := l.symAttrs["sym"]
		if hidden := s != nil && s.Visibility == uint8(elf.STV_HIDDEN); hidden != tt.hidden {
			t.Errorf("%s: hidden %v, want %v", tt.src, hidden, tt.hidden)
		}
	}
	// The other attributes behind the "*" are the declaration's, as in gcc.
	prog, l := parseAttrs(`extern int * __attribute__((weak)) __attribute__((visibility("hidden"))) sym(int);`)
	if l.errors > 0 || !prog.Children[0].IsWeak {
		t.Errorf("weak behind the * and in front of a visibility: not applied (%s)", l.firstError)
	}
}

// TestAttrVisibilityValue: gcc looks at the argument of a visibility where the
// attribute counts, for a function or an object with linkage. Elsewhere the
// attribute is ignored with the warning for that place, whatever it says.
func TestAttrVisibilityValue(t *testing.T) {
	const (
		notString = "error: visibility argument not a string"
		notOne    = "error: attribute 'visibility' argument must be one of 'default', 'hidden', 'protected', or 'internal'"
		ignored   = "warning: 'visibility' attribute ignored"
		pointer   = "warning: 'visibility' attribute ignored on non-class types"
	)
	files, want := map[string]string{}, map[string]string{}
	for i, tt := range []struct{ src, want string }{
		{`int a __attribute__((visibility(L"hidden"))), b __attribute__((visibility(u8"hidden\0x")));`, ""},
		{`int __attribute__((visibility("bogus"))) a;`, notOne},
		{`int a __attribute__((visibility(""))); `, notOne},
		{`int a __attribute__((visibility(3)));`, notString},
		{`[[gnu::visibility("bogus")]] int a;`, notOne},
		{`[[gnu::visibility(3)]] int a;`, notString},
		{`void f(void) { extern int a __attribute__((visibility("bogus"))); }`, notOne},
		{`int f(void) __attribute__((visibility("bogus")));`, notOne},
		{`static int f(void); int f(void) __attribute__((visibility("bogus")));`, notOne},
		{`static int a __attribute__((visibility("bogus")));`, ignored},
		{`static int a __attribute__((visibility("hidden")));`, ignored},
		{`static int f(void) __attribute__((visibility("bogus")));`, ignored},
		{`typedef int a __attribute__((visibility("bogus")));`, ignored},
		{`struct s { int a __attribute__((visibility("bogus"))); };`, ignored},
		{`void f(void) { int a __attribute__((visibility("bogus"))); }`, ignored},
		{`void f(void) { static int a __attribute__((visibility(3))); }`, ignored},
		{`void f([[gnu::visibility("bogus")]] int p);`, ignored},
		{`int * [[gnu::visibility("bogus")]] z;`, pointer},
		{`int * [[gnu::visibility(3)]] z;`, pointer},
		{`int * __attribute__((visibility("bogus"))) f(void);`, pointer},
	} {
		name := fmt.Sprintf("v%d.c", i)
		files[name], want[name] = tt.src+"\n", tt.want
	}
	dir := tree(t, files)
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for name, src := range files {
		for _, cc := range compilers {
			r := runIn(t, dir, cc, "-c", "-o", os.DevNull, name)
			text := strings.NewReplacer("‘", "'", "’", "'").Replace(r.stderr)
			isError := strings.HasPrefix(want[name], "error: ")
			message := strings.TrimPrefix(want[name], "error: ")
			if (r.status != 0) != isError || want[name] == "" && text != "" ||
				!regexp.MustCompile("(?m)"+regexp.QuoteMeta(message)+`( \[|$)`).MatchString(text) {
				t.Errorf("%s: %s: exit %d, want %q\n%s", filepath.Base(cc), strings.TrimSpace(src), r.status, want[name], text)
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
		"void f(int x __attribute__((aligned(8))));",
		"void f(void) { int x __attribute__((weak)); }",
		"void f(void) { register int x __attribute__((section(\"a\"))); }",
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
		"void f(void) __attribute__((constructor(65536)));",
		"void f(void) __attribute__((constructor(-1)));",
		"int n; void f(void) __attribute__((constructor(n)));",
		// Not implemented, and not to be ignored: unsupportedAttrs.
		"typedef int v4 __attribute__((mode(V4DI)));",
		"struct s { int a; } __attribute__((scalar_storage_order(\"big-endian\")));",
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

// TestAttrBlockScopeTag: a block-scope definition is recognised with an
// attribute in front of the tag. (Behind it, gcc has none: TestAttrPlaces.)
func TestAttrBlockScopeTag(t *testing.T) {
	prog, l := parseAttrs(`struct s { int a; };
int f(void) { struct __attribute__((packed)) s { char c; long b; }; struct s x; return sizeof x; }`)
	if l.errors > 0 {
		t.Fatal(l.firstError)
	}
	body := prog.Children[1].Children[0]
	if def := body.Children[0]; def.Kind != KindStructDef || def.Name == "s" || !def.IsPacked {
		t.Errorf("inner definition: kind %v, name %q, packed %v", def.Kind, def.Name, def.IsPacked)
	}
}

// TestFunctionAttrIgnored: an attribute that says something about a function
// only (constructor, destructor, gnu_inline, returns_twice) is ignored on a
// variable, a member, a parameter, a typedef name and a type, and an asm label
// on an automatic variable, each with the warning that gcc 13 on this host
// gives for the declaration, in gcc's words.
func TestFunctionAttrIgnored(t *testing.T) {
	const asm = "warning: ignoring 'asm' specifier for non-static local variable "
	ignored := func(names ...string) (w []string) {
		for _, name := range names {
			w = append(w, "warning: '"+name+"' attribute ignored")
		}
		return w
	}
	for _, tt := range []struct {
		src  string
		want []string
	}{
		{"int v __attribute__((constructor));", ignored("constructor")},
		{"__attribute__((destructor)) int v;", ignored("destructor")},
		{"int v __attribute__((__constructor__)) = 3; int main(void) { return v; }", ignored("constructor")},
		{"int v __attribute__((constructor(101)));", ignored("constructor")},
		{"extern int v __attribute__((constructor));", ignored("constructor")},
		{"int *p __attribute__((constructor)) = 0, **q = &p;", ignored("constructor")},
		{"void (*fp)(void) __attribute__((constructor));", ignored("constructor")},
		{"void (*__attribute__((constructor)) fp)(void);", ignored("constructor")},
		{"int (*fp)(void) __attribute__((returns_twice));", ignored("returns_twice")},
		{"int v __attribute__((gnu_inline));", ignored("gnu_inline")},
		{"int v __attribute__((returns_twice));", ignored("returns_twice")},
		{"int v __attribute__((constructor, aligned(16)));", ignored("constructor")},
		{"int v __attribute__((constructor)) __attribute__((weak));", ignored("constructor")},
		{"__attribute__((constructor)) int a, b;", ignored("constructor", "constructor")},
		{"int a __attribute__((constructor)), g(void) __attribute__((constructor));", ignored("constructor")},
		{"__attribute__((constructor)) void f(void), (*fp)(void);", ignored("constructor")},
		{"void f(void) __attribute__((constructor)); int v __attribute__((constructor, unused)) = 3;", ignored("constructor")},
		{"enum e { A } v __attribute__((constructor));", ignored("constructor")},
		{"__attribute__((constructor)) struct s { int a; } v;", ignored("constructor")},
		{"typedef int T __attribute__((constructor));", ignored("constructor")},
		{"__attribute__((constructor)) typedef int T;", ignored("constructor")},
		{"typedef int T __attribute__((destructor)), U;", ignored("destructor")},
		{"struct s { int m __attribute__((constructor)); };", ignored("constructor")},
		{"union u { int m __attribute__((destructor)); };", ignored("destructor")},
		{"struct s { void (*m)(void) __attribute__((constructor)); int (*n)(void) __attribute__((returns_twice)); };", ignored("constructor", "returns_twice")},
		{"void f(int p __attribute__((constructor)));", ignored("constructor")},
		{"int f(int (*cb)(void) __attribute__((constructor)));", ignored("constructor")},
		{"void f(void) { int v __attribute__((constructor)); v = 1; }", ignored("constructor")},
		{"void f(void) { static int v __attribute__((destructor)); v = 1; }", ignored("destructor")},
		{"void f(void) { extern int v __attribute__((constructor)); v = 1; }", ignored("constructor")},
		{"void f(void) { for (int i __attribute__((constructor)) = 0; i < 1; i++); }", ignored("constructor")},
		{"struct __attribute__((constructor)) s { int a; };", []string{"warning: 'constructor' attribute does not apply to types"}},
		{"enum __attribute__((destructor)) e { A };", []string{"warning: 'destructor' attribute does not apply to types"}},
		{"struct s { int a; } __attribute__((constructor));", []string{"warning: 'constructor' attribute does not apply to types"}},
		{"struct s { int a; } __attribute__((constructor)) v;", []string{"warning: 'constructor' attribute does not apply to types"}},
		{"struct s { int a; } __attribute__((no_instrument_function));", []string{"warning: 'no_instrument_function' attribute does not apply to types"}},
		{"enum e { A } __attribute__((no_instrument_function));", []string{"warning: 'no_instrument_function' attribute does not apply to types"}},
		// with an argument that is no priority: gcc looks at it on a function only
		{"int v __attribute__((constructor(\"x\")));", ignored("constructor")},
		{"int v __attribute__((destructor(\"x\"))), w __attribute__((constructor(70000)));", ignored("destructor", "constructor")},
		{"struct s { int a __attribute__((constructor(\"x\"))); };", ignored("constructor")},
		{"void f(void) { int v __attribute__((destructor(-1))); v = 1; }", ignored("destructor")},
		{"void f(void) { static void (*p)(void) __attribute__((constructor(\"x\"))); (void)p; }", ignored("constructor")},
		{"struct __attribute__((constructor(\"x\"))) s { int a; };", []string{"warning: 'constructor' attribute does not apply to types"}},
		// on a function it is not ignored, in a block either
		{"void f(void) __attribute__((constructor)), g(void) __attribute__((destructor)); int v;", nil},
		{"void f(void) { void g(void) __attribute__((constructor)); g(); }", nil},

		{"void f(void) { int x __asm__(\"foo\"); x = 1; }", []string{asm + "'x'"}},
		{"int f(void) { int x __asm__(\"foo\") = 1; return x; }", []string{asm + "'x'"}},
		{"int f(void) { int a[2] __asm__(\"foo\") = {1, 2}; struct { int m; } s __asm__(\"bar\") = {3}; return a[1] + s.m; }", []string{asm + "'a'", asm + "'s'"}},
		{"int f(void) { int n = 0; for (int i __asm__(\"i\") = 0; i < 3; i++) n += i; return n; }", []string{asm + "'i'"}},
		{"void f(void) { int x __asm__(\"\"); x = 1; }", []string{asm + "'x'"}},
		{"int f(void) { int x __asm__(\"foo\") = 1, y __asm__(\"foo\") = 2; return x + y; }", []string{asm + "'x'", asm + "'y'"}},
		{"int f(void) { int x __asm__(\"f\") = 1; return x; }", []string{asm + "'x'"}},
		{"int f(void) { int *p __asm__(\"foo\") = 0; { int p __asm__(\"bar\") = 2; return p; } }", []string{asm + "'p'", asm + "'p'"}},
		{"int f(void) { volatile int x __asm__(\"foo\") __attribute__((unused)) = 1; return x; }", []string{asm + "'x'"}},
		// a variable with a symbol keeps its label
		{"int f(void) { extern int x __asm__(\"foo\"); return x; }", nil},
		{"int f(void) { int g(void) __asm__(\"gg\"); return g(); }", nil},
	} {
		err, warnings := compileWarnings(t, tt.src+"\n")
		var want strings.Builder
		for _, w := range tt.want {
			want.WriteString("test.c:1: " + w + "\n")
		}
		if err != "" || warnings != want.String() {
			t.Errorf("%s\n\tgot error %q, warnings %q\n\twant warnings %q", tt.src, err, warnings, want.String())
		}
	}

	// The ignored attribute leaves nothing behind, and the label names nothing.
	prog, l := parseAttrs("int v __attribute__((constructor(101), destructor)) = 1;\nvoid f(void) { int x __asm__(\"foo\") = 1; }\n")
	if s := l.symAttrs["v"]; l.errors != 0 || s != nil && (s.InitArray != "" || s.FiniArray != "") || len(prog.AsmLabels) != 0 {
		t.Errorf("%d errors, attributes of v %+v, asm labels %v", l.errors, l.symAttrs["v"], prog.AsmLabels)
	}

	// What is still an error: gcc accepts the first (known difference: gaston
	// has no global register variables) and rejects the others ("constructor priorities must be
	// integers from 0 to 65535 inclusive").
	for _, tt := range []struct{ src, want string }{
		{"register int x __asm__(\"x19\"); int f(void) { return x; }", "global register variable is not supported"},
		{"void f(void) __attribute__((constructor(65536)));", "bad argument of attribute 'constructor'"},
		{"void f(void) __attribute__((constructor(\"x\")));", "bad argument of attribute 'constructor'"},
		{"void f(void) __attribute__((destructor(-1)));", "bad argument of attribute 'destructor'"},
		{"int a __attribute__((constructor(\"x\"))), g(void) __attribute__((constructor(\"x\")));", "bad argument of attribute 'constructor'"},
		{"__attribute__((constructor(\"x\"))) int a, g(void);", "bad argument of attribute 'constructor'"},
		{"void f(void) __attribute__((constructor(101))) __attribute__((destructor(\"y\")));", "bad argument of attribute 'destructor'"},
		{"__attribute__((constructor(\"x\"))) void f(void) { }", "bad argument of attribute 'constructor'"},
	} {
		if err, _ := compileWarnings(t, tt.src+"\n"); !strings.Contains(err, tt.want) {
			t.Errorf("%s\n\tgot error %q, want %q", tt.src, err, tt.want)
		}
	}
}

// TestPackedEnum: "packed" between "enum" and what is defined makes the type
// the smallest that holds the constants, as it does after the closing brace.
// Each row asserts the size and the alignment that gcc 13 has, and whether the
// type is signed; with GASTON_CHECK_GCC gcc is asked to compile the same text,
// which it does only if it agrees.
func TestPackedEnum(t *testing.T) {
	is := func(typ string, size int, signed bool) string {
		sign := ">"
		if signed {
			sign = "<"
		}
		return fmt.Sprintf(" _Static_assert(sizeof(%[1]s) == %[2]d && _Alignof(%[1]s) == %[2]d && (%[1]s)-1 %[3]s 0, \"\");", typ, size, sign)
	}
	accepted := []string{
		"enum __attribute__((packed)) e { A, B };" + is("enum e", 1, false),
		"enum __attribute__((__packed__)) e { A, B, };" + is("enum e", 1, false),
		"enum __attribute__((packed)) e { A = 255 };" + is("enum e", 1, false),
		"enum __attribute__((packed)) e { A = 256 };" + is("enum e", 2, false),
		"enum __attribute__((packed)) e { A = -1, B = 127 };" + is("enum e", 1, true),
		"enum __attribute__((packed)) e { A = -1, B = 128 };" + is("enum e", 2, true),
		"enum __attribute__((packed)) e { A = -129 };" + is("enum e", 2, true),
		"enum __attribute__((packed)) e { A = 65535 };" + is("enum e", 2, false),
		"enum __attribute__((packed)) e { A = 65536 };" + is("enum e", 4, false),
		"enum __attribute__((packed)) e { A = 0x7fffffff };" + is("enum e", 4, false),
		"enum __attribute__((packed)) e { A = -1, B = 0x7fffffff };" + is("enum e", 4, true),
		"enum __attribute__((packed)) e { A = 0x100000000 };" + is("enum e", 8, false),
		"enum __attribute__((packed)) e { A = -1, B = 0x80000000 };" + is("enum e", 8, true),
		"typedef enum __attribute__((packed)) { A, B } T;" + is("T", 1, false),
		"enum __attribute__((packed)) { A, B } v;" + is("__typeof__(v)", 1, false),
		"struct s { enum __attribute__((packed)) { A, B } v; int i; };" + is("__typeof__(((struct s *)0)->v)", 1, false),
		"enum __attribute__((packed)) e { A, B } f(void);" + is("__typeof__(f())", 1, false),
		"int n = sizeof(enum __attribute__((packed)) { A, B }); _Static_assert(sizeof(enum __attribute__((packed)) { C, D }) == 1, \"\");",
		// with other attributes, and twice
		"enum __attribute__((packed, unused)) e { A, B };" + is("enum e", 1, false),
		"enum __attribute__((deprecated, packed)) e { A, B };",
		"enum __attribute__((unused)) __attribute__((packed)) e { A, B } v;" + is("enum e", 1, false),
		"enum __attribute__((packed)) e { A, B } __attribute__((packed)) v;" + is("enum e", 1, false),
		// The constants are int, as those of any enum whose values int holds.
		"enum __attribute__((packed)) e { A, B = 200 }; _Static_assert(sizeof(A) == 4 && sizeof(B) == 4 && sizeof(+(enum e)B) == 4, \"\");",
		"enum __attribute__((packed)) e { A = 0x100000000 }; _Static_assert(sizeof(A) == 8, \"\");",
		// A member, a bit-field as wide as the type, and the types it is compatible with.
		"enum __attribute__((packed)) e { A, B }; struct s { char c; enum e v; char d; }; _Static_assert(sizeof(struct s) == 3, \"\");",
		"enum __attribute__((packed)) e { A, B }; struct s { enum e v : 8, w : 2; }; _Static_assert(sizeof(struct s) == 2, \"\");",
		"enum __attribute__((packed)) e { A, B } v; unsigned char *p = &v; _Static_assert(_Generic(v, unsigned char: 1, default: 0), \"\");",
		"enum __attribute__((packed)) e { A = -1 } v; signed char *p = &v; _Static_assert(_Generic(v, signed char: 1, default: 0), \"\");",
		"enum __attribute__((packed)) e { A = 256 } v; unsigned short *p = &v; _Static_assert(_Generic(v, unsigned short: 1, default: 0), \"\");",
		// On a tag that is referred to it changes nothing, and gcc says nothing.
		"enum e { A, B }; enum __attribute__((packed)) e v;" + is("enum e", 4, false),
		"enum __attribute__((packed)) e; enum e { A, B };" + is("enum e", 4, false),
		"enum __attribute__((packed)) e { A, B }; enum e; enum __attribute__((packed)) e v;" + is("enum e", 1, false),
		// The enum was referred to before: its qualified versions are packed too.
		"enum e; const enum e *p; volatile enum e *q; enum e { A } __attribute__((packed)); _Static_assert(sizeof *p == 1 && sizeof *q == 1, \"\");",
		"enum e; const enum e *p; enum __attribute__((packed)) e { A }; _Static_assert(sizeof *p == 1, \"\");",
		"enum e; const enum e *p; enum e { A = 256 } __attribute__((packed)) v; _Static_assert(sizeof *p == 2 && sizeof v == 2, \"\");",
	}
	for _, src := range accepted {
		if err, warnings := compileWarnings(t, src+"\n"); err != "" || warnings != "" {
			t.Errorf("%s\n\tgot error %q, warnings %q", src, err, warnings)
		}
	}
	// What is an error. ("aligned" on an enumerated type: TestEnumAligned.)
	refused := []struct{ src, want string }{
		{"enum __attribute__((packed)) e { A, B }; struct s { enum e v : 9; };", "width of bit-field 'v' exceeds its type"},
		{"enum __attribute__((packed)) e { A, B }; enum e { C };", "redefinition of 'enum e'"},
		{"enum __attribute__((packed(1))) e { A, B };", "wrong number of arguments specified for 'packed' attribute"},
		{"enum __attribute__((packed)) { };", "syntax error"},
		{"enum __attribute__((packed)) e { A, B }; _Static_assert(sizeof(enum e) == 4, \"four\");", "four"},
	}
	for _, tt := range refused {
		if err, _ := compileWarnings(t, tt.src+"\n"); !strings.Contains(err, tt.want) {
			t.Errorf("%s\n\tgot error %q, want %q", tt.src, err, tt.want)
		}
	}
	if !checkGcc() {
		return
	}
	files := make(map[string]string)
	for i, src := range accepted {
		files[fmt.Sprintf("a%d.c", i)] = src + "\n"
	}
	for i, tt := range refused {
		files[fmt.Sprintf("r%d.c", i)] = tt.src + "\n"
	}
	dir := tree(t, files)
	for i, src := range accepted {
		if r := runIn(t, dir, "gcc", "-fsyntax-only", fmt.Sprintf("a%d.c", i)); r.status != 0 || r.stderr != "" {
			t.Errorf("gcc: %s\n%s", src, r.stderr)
		}
	}
	for i, tt := range refused {
		if r := runIn(t, dir, "gcc", "-fsyntax-only", fmt.Sprintf("r%d.c", i)); r.status == 0 {
			t.Errorf("gcc accepts: %s\n%s", tt.src, r.stderr)
		}
	}
}

// TestEnumMode: the attribute "mode" where it is that of an enumerated type,
// after "enum" or after the list of the constants, gives the type itself the
// integer type of the mode, as gcc does: unsigned unless a constant is
// negative. The constants keep their types. The last mode counts, and it
// counts more than "packed". On a tag that is only referred to gcc ignores
// it and says nothing. With GASTON_CHECK_GCC gcc is asked to compile the same
// text and must agree.
func TestEnumMode(t *testing.T) {
	is := func(typ string, size int, signed bool) string {
		sign := ">"
		if signed {
			sign = "<"
		}
		return fmt.Sprintf(" _Static_assert(sizeof(%[1]s) == %[2]d && _Alignof(%[1]s) == %[2]d && (%[1]s)-1 %[3]s 0, \"\");", typ, size, sign)
	}
	accepted := []string{
		"enum e { A } __attribute__((mode(QI)));" + is("enum e", 1, false),
		"enum e { A } __attribute__((mode(HI)));" + is("enum e", 2, false),
		"enum e { A } __attribute__((mode(SI)));" + is("enum e", 4, false),
		"enum e { A } __attribute__((mode(DI)));" + is("enum e", 8, false),
		"enum e { A } __attribute__((mode(TI)));" + is("enum e", 16, false),
		"enum e { A = -1 } __attribute__((mode(TI)));" + is("enum e", 16, true),
		"enum e { A } __attribute__((mode(byte)));" + is("enum e", 1, false),
		"enum e { A } __attribute__((mode(word)));" + is("enum e", 8, false),
		"enum e { A } __attribute__((mode(pointer)));" + is("enum e", 8, false),
		"enum e { A } __attribute__((mode(libgcc_cmp_return)));" + is("enum e", 4, false),
		"enum e { A } __attribute__((__mode__(__QI__)));" + is("enum e", 1, false),
		"enum e { A = -1 } __attribute__((mode(QI)));" + is("enum e", 1, true),
		"enum e { A = -1 } __attribute__((mode(DI)));" + is("enum e", 8, true),
		// what fits
		"enum e { A = 255 } __attribute__((mode(QI)));" + is("enum e", 1, false),
		"enum e { A = -128, B = 127 } __attribute__((mode(QI)));" + is("enum e", 1, true),
		"enum e { A = 65535 } __attribute__((mode(HI)));" + is("enum e", 2, false),
		"enum e { A = -32768 } __attribute__((mode(HI)));" + is("enum e", 2, true),
		"enum e { A = 0xffffffff } __attribute__((mode(SI)));" + is("enum e", 4, false),
		"enum e { A = 0x100000000 } __attribute__((mode(DI)));" + is("enum e", 8, false),
		// before the tag, without a tag, and where a type can be defined
		"enum __attribute__((mode(HI))) e { A };" + is("enum e", 2, false),
		"enum __attribute__((mode(QI))) { A, B } v;" + is("__typeof__(v)", 1, false),
		"typedef enum { A, B } __attribute__((__mode__(__QI__))) T; T v;" + is("T", 1, false),
		"enum e { A } __attribute__((mode(QI))) v, w; _Static_assert(sizeof v == 1 && sizeof w == 1, \"\");" + is("enum e", 1, false),
		"enum e { A } __attribute__((mode(QI))) *p; _Static_assert(sizeof *p == 1, \"\");" + is("enum e", 1, false),
		"enum e { A } __attribute__((mode(QI))) f(void); _Static_assert(sizeof f() == 1, \"\");",
		"struct s { enum e { A } __attribute__((mode(QI))) m; }; _Static_assert(sizeof(struct s) == 1, \"\");" + is("enum e", 1, false),
		"struct s { enum __attribute__((mode(HI))) { A, B } v; char c; }; _Static_assert(sizeof(struct s) == 4, \"\");",
		"void f(void) { enum e { A } __attribute__((mode(QI))) v; _Static_assert(sizeof v == 1 && sizeof(enum e) == 1, \"\"); }",
		"int x = sizeof(enum { A } __attribute__((mode(QI)))); _Static_assert(sizeof(enum { B } __attribute__((mode(HI)))) == 2, \"\");",
		// The enum was referred to before: its qualified versions are complete too.
		"enum e; const enum e *p; enum e { A } __attribute__((mode(QI))); _Static_assert(sizeof *p == 1, \"\");",
		// The last mode counts, with other attributes between, and "packed" does not.
		"enum e { A } __attribute__((mode(HI))) __attribute__((mode(QI)));" + is("enum e", 1, false),
		"enum e { A } __attribute__((mode(HI), mode(QI)));" + is("enum e", 1, false),
		"enum __attribute__((mode(HI))) e { A } __attribute__((mode(QI)));" + is("enum e", 1, false),
		"enum e { A = 300 } __attribute__((mode(QI), mode(HI)));" + is("enum e", 2, false),
		"enum __attribute__((mode(QI))) e { A = 300 } __attribute__((mode(HI)));" + is("enum e", 2, false),
		"enum e { A } __attribute__((mode(HI), packed));" + is("enum e", 2, false),
		"enum e { A } __attribute__((packed, mode(SI)));" + is("enum e", 4, false),
		"enum e { A } __attribute__((packed)) __attribute__((mode(HI)));" + is("enum e", 2, false),
		"enum __attribute__((packed)) __attribute__((mode(HI))) e { A };" + is("enum e", 2, false),
		"enum __attribute__((mode(HI))) e { A } __attribute__((packed));" + is("enum e", 2, false),
		"enum __attribute__((packed)) e { A } __attribute__((mode(HI)));" + is("enum e", 2, false),
		"enum e { A } __attribute__((unused)) __attribute__((mode(QI)));" + is("enum e", 1, false),
		"enum e { A } __attribute__((mode(QI))) __attribute__((unused)) __attribute__((packed));" + is("enum e", 1, false),
		// The constants are int, or what the value needs.
		"enum e { A } __attribute__((mode(QI))); _Static_assert(sizeof(A) == 4 && sizeof(+(enum e)A) == 4, \"\");",
		"enum e { A } __attribute__((mode(DI))); _Static_assert(sizeof(A) == 4, \"\");",
		"enum e { A = 0x100000000 } __attribute__((mode(DI))); _Static_assert(sizeof(A) == 8, \"\");",
		// A member, bit-fields as wide as the type, and the types it is compatible with.
		"enum e { A } __attribute__((mode(HI))); struct s { char c; enum e v; char d; }; _Static_assert(sizeof(struct s) == 6, \"\");",
		"enum e { A, B } __attribute__((mode(QI))); struct s { enum e a : 1; enum e b : 7; enum e c : 8; }; _Static_assert(sizeof(struct s) == 2, \"\");",
		"enum e { A } __attribute__((mode(QI))) v; unsigned char *p = &v; _Static_assert(_Generic(v, unsigned char: 1, default: 0), \"\");",
		"enum e { A = -1 } __attribute__((mode(QI))) v; signed char *p = &v; _Static_assert(_Generic(v, signed char: 1, default: 0), \"\");",
		"enum e { A } __attribute__((mode(HI))) v; unsigned short *p = &v;",
		"enum e { A } __attribute__((mode(word))) v; unsigned long *p = &v; _Static_assert(_Generic(v, unsigned long: 1, default: 0), \"\");",
		"enum e { A = -1 } __attribute__((mode(DI))) v; long *p = &v; _Static_assert(_Generic(v, long: 1, default: 0), \"\");",
		"enum e { A } __attribute__((mode(QI))); enum e f(void); unsigned char f(void) { return 0; }",
		"enum e { A } __attribute__((mode(DI))); enum e f(void); unsigned long f(void) { return 0; }",
		// The mode of what is declared is another matter: the enum keeps its type.
		"enum e { A } v __attribute__((mode(QI))); _Static_assert(sizeof v == 1, \"\");" + is("enum e", 4, false),
		"enum e { A }; enum e __attribute__((mode(QI))) v; _Static_assert(sizeof v == 1, \"\");" + is("enum e", 4, false),
		"__attribute__((mode(QI))) enum e { A } v; _Static_assert(sizeof v == 1, \"\");" + is("enum e", 4, false),
		"enum e { A } const __attribute__((mode(QI))) v; _Static_assert(sizeof v == 1, \"\");" + is("enum e", 4, false),
		"typedef enum e { A } T __attribute__((mode(QI)));" + is("T", 1, false) + is("enum e", 4, false),
		"enum e { A } __attribute__((mode(QI))); enum e v __attribute__((mode(HI))); _Static_assert(sizeof v == 2, \"\");" + is("enum e", 1, false),
		"enum e { A } __attribute__((mode(QI))) v __attribute__((mode(HI))); _Static_assert(sizeof v == 2, \"\");" + is("enum e", 1, false),
		// On a tag that is referred to it changes nothing, whatever the mode.
		"enum e { A }; enum __attribute__((mode(QI))) e v; _Static_assert(sizeof v == 4, \"\");" + is("enum e", 4, false),
		"enum __attribute__((mode(QI))) e; enum e { A };" + is("enum e", 4, false),
		"enum e { A }; enum __attribute__((mode(SF))) e v; _Static_assert(sizeof v == 4, \"\");",
	}
	for _, src := range accepted {
		if err, warnings := compileWarnings(t, src+"\n"); err != "" || warnings != "" {
			t.Errorf("%s\n\tgot error %q, warnings %q", src, err, warnings)
		}
	}
	// In a parameter list, where gcc gives this warning.
	const hidden = "test.c:1: warning: 'enum e' declared inside parameter list will not be visible outside of this definition or declaration\n"
	if err, warnings := compileWarnings(t, `void f(enum e { A } __attribute__((mode(QI))) p) { _Static_assert(sizeof p == 1, ""); }`+"\n"); err != "" || warnings != hidden {
		t.Errorf("enum in a parameter list: got error %q, warnings %q", err, warnings)
	}
	// gcc refuses each of these too; where the texts differ, gcc's is the comment.
	refused := []struct{ src, want string }{
		{"enum e { A = 256 } __attribute__((mode(QI)));", "specified mode too small for enumerated values"},
		{"enum e { A = -129 } __attribute__((mode(QI)));", "specified mode too small for enumerated values"},
		{"enum e { A = -1, B = 128 } __attribute__((mode(QI)));", "specified mode too small for enumerated values"},
		{"enum e { A = -1, B = 255 } __attribute__((mode(QI)));", "specified mode too small for enumerated values"},
		{"enum e { A = 65536 } __attribute__((mode(HI)));", "specified mode too small for enumerated values"},
		{"enum e { A = 0x100000000 } __attribute__((mode(SI)));", "specified mode too small for enumerated values"},
		{"enum e { A = -1, B = 0x80000000 } __attribute__((mode(SI)));", "specified mode too small for enumerated values"},
		{"enum __attribute__((mode(QI))) e { A = 300 };", "specified mode too small for enumerated values"},
		{"enum e { A = 300 } __attribute__((mode(HI), mode(QI)));", "specified mode too small for enumerated values"},
		{"enum e { A } __attribute__((mode(SF)));", "cannot use mode 'SF' for enumerated types"},
		{"enum e { A } __attribute__((mode(DF)));", "cannot use mode 'DF' for enumerated types"},
		{"enum e { A } __attribute__((mode(TF)));", "cannot use mode 'TF' for enumerated types"},
		{"enum e { A } __attribute__((mode(CSI)));", "cannot use mode 'CSI' for enumerated types"},
		{"enum e { A } __attribute__((mode(DC)));", "cannot use mode 'DC' for enumerated types"},
		{"enum e { A } __attribute__((mode(SF), mode(QI)));", "cannot use mode 'SF' for enumerated types"},
		{"enum e { A } __attribute__((mode(QI), mode(SF)));", "cannot use mode 'SF' for enumerated types"},
		{"enum __attribute__((mode(SF))) e { A } __attribute__((mode(HI)));", "cannot use mode 'SF' for enumerated types"},
		{"enum e { A } __attribute__((mode(XX)));", "unknown machine mode 'XX'"},
		{"enum e { A } __attribute__((mode(BI)));", "unable to emulate 'BI'"},
		{"enum e { A } __attribute__((mode(HF)));", "machine mode 'HF' is not supported"}, // cannot use mode 'HF' for enumerated types
		{"enum e { A } __attribute__((mode));", "wrong number of arguments specified for 'mode' attribute"},
		{"enum e { A } __attribute__((mode(QI, HI)));", "wrong number of arguments specified for 'mode' attribute"},
		{"enum e { A } __attribute__((mode(QI))); struct s { enum e v : 9; };", "width of bit-field 'v' exceeds its type"},
		{"enum e { A } __attribute__((mode(QI))); enum e { B };", "redefinition of 'enum e'"},
		{"enum e { A } __attribute__((mode(DI))); enum e f(void); unsigned long long f(void) { return 0; }", "conflicting types for 'f'"},
		{"enum e { A } __attribute__((mode(QI))); enum e f(void); unsigned f(void) { return 0; }", "conflicting types for 'f'"},
		{"enum e { A } __attribute__((mode(QI))); _Static_assert(sizeof(enum e) == 4, \"four\");", "four"},
		{"enum e { A } const __attribute__((mode(QI))) v; _Static_assert(sizeof(enum e) == 1, \"one\");", "one"},
		{"enum e { A }; enum __attribute__((mode(QI))) e v; _Static_assert(sizeof v == 1, \"one\");", "one"},
	}
	for _, tt := range refused {
		if err, _ := compileWarnings(t, tt.src+"\n"); !strings.Contains(err, tt.want) {
			t.Errorf("%s\n\tgot error %q, want %q", tt.src, err, tt.want)
		}
	}
	if !checkGcc() {
		return
	}
	files := make(map[string]string)
	for i, src := range accepted {
		files[fmt.Sprintf("a%d.c", i)] = src + "\n"
	}
	for i, tt := range refused {
		files[fmt.Sprintf("r%d.c", i)] = tt.src + "\n"
	}
	dir := tree(t, files)
	for i, src := range accepted {
		// gcc warns of an enum that is declared in a parameter list; gaston does not.
		r := runIn(t, dir, "gcc", "-fsyntax-only", fmt.Sprintf("a%d.c", i))
		if r.status != 0 || r.stderr != "" && !strings.Contains(r.stderr, "declared inside parameter list") {
			t.Errorf("gcc: %s\n%s", src, r.stderr)
		}
	}
	for i, tt := range refused {
		if r := runIn(t, dir, "gcc", "-fsyntax-only", fmt.Sprintf("r%d.c", i)); r.status == 0 {
			t.Errorf("gcc accepts: %s\n%s", tt.src, r.stderr)
		} else if !strings.Contains(tt.want, "is not supported") && !strings.Contains(tt.want, "redefinition") &&
			!strings.Contains(tt.want, "width of bit-field") && !strings.Contains(r.stderr, tt.want) {
			t.Errorf("gcc: %s\n\twant %q\n%s", tt.src, tt.want, r.stderr)
		}
	}
}

// TestFunctionSection: a function is in the section that its attribute
// names, and the section holds code because a function is in it: its name
// need not begin with ".text" (such a function was left out of the object).
// Each function's symbol is in its section, as in gcc's object
// (GASTON_CHECK_GCC). testdata/func_section.c runs such functions. The
// sections that gaston's objects are in are no place for a function, which is
// an error here (gcc lets the assembler decide).
func TestFunctionSection(t *testing.T) {
	bin := driverBin(t)
	const src = `__attribute__((section("mysec"))) int g(int x) { return x + 1; }
__attribute__((section(".init.text"))) int h(int x) { return x + 2; }
__attribute__((section(".text.hot"))) int k(int x) { return x + 3; }
static int s(int x) __attribute__((section("mysec"), used));
static int s(int x) { return g(x) * 2; }
int late(int x);
int late(int x) __attribute__((section(".exit.text")));
int late(int x) { return h(x) - k(x); }
__attribute__((section("weaksec"), weak)) int w(void) { return 5; }
int plain(void) { return w(); }
`
	want := map[string]string{"g": "mysec", "h": ".init.text", "k": ".text.hot", "s": "mysec", "late": ".exit.text", "w": "weaksec", "plain": ".text"}
	dir := tree(t, map[string]string{"a.c": src})
	for _, cc := range []string{bin, "gcc"} {
		if cc == "gcc" && !checkGcc() {
			continue
		}
		obj := filepath.Join(dir, filepath.Base(cc)+".o")
		if r := runIn(t, dir, cc, "-c", "-o", obj, "a.c"); r.status != 0 || r.stderr != "" {
			t.Fatalf("%s: exit %d\n%s", cc, r.status, r.stderr)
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
		got := make(map[string]string)
		for _, sym := range syms {
			if _, ok := want[sym.Name]; !ok || elf.ST_TYPE(sym.Info) != elf.STT_FUNC {
				continue
			}
			sec := f.Sections[sym.Section]
			got[sym.Name] = sec.Name
			if sec.Type != elf.SHT_PROGBITS || sec.Flags != elf.SHF_ALLOC|elf.SHF_EXECINSTR {
				t.Errorf("%s: section %s of '%s' has type %v and flags %v", cc, sec.Name, sym.Name, sec.Type, sec.Flags)
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: functions are in\n\t%v, want\n\t%v", cc, got, want)
		}
	}
	for _, tt := range []struct{ src, says string }{
		{`void f(void) __attribute__((section(".data"))); void f(void) {}`, `section ".data" holds objects; function 'f' cannot be placed in it`},
		{`__attribute__((section(".bss"))) void f(void) {}`, `section ".bss" holds objects; function 'f' cannot be placed in it`},
		{`__attribute__((section(".rodata"))) void f(void) {}`, `section ".rodata" holds objects; function 'f' cannot be placed in it`},
		{`__attribute__((section(".tdata"))) void f(void) {}`, `section ".tdata" holds objects; function 'f' cannot be placed in it`},
		{`__attribute__((section(".tbss"))) void f(void) {}`, `section ".tbss" holds objects; function 'f' cannot be placed in it`},
		{`__attribute__((section(".init_array"))) void f(void) {}`, `section ".init_array" holds objects; function 'f' cannot be placed in it`},
		{`__attribute__((section(".fini_array.00100"))) void f(void) {}`, `section ".fini_array.00100" holds objects; function 'f' cannot be placed in it`},
		// gcc: 'f' causes a section type conflict with 'v'
		{`int v __attribute__((section("s"))) = 1; __attribute__((section("s"))) void f(void) {}`, `section "s" holds functions; variable 'v' cannot be placed in it`},
		{`__attribute__((section("s"))) void f(void) {} int v __attribute__((section("s"))) = 1;`, `section "s" holds functions; variable 'v' cannot be placed in it`},
		// A declaration puts nothing in a section.
		{`extern int v __attribute__((section("s"))); __attribute__((section("s"))) void f(void) {} int g(void) { return v; }`, ""},
		{`int v __attribute__((section("s"))) = 1; void f(void) __attribute__((section("s")));`, ""},
		{`__attribute__((section(".text"))) void f(void) {} void g(void) {}`, ""},
	} {
		dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
		got := runIn(t, dir, bin, "-c", "-o", os.DevNull, "a.c")
		if (got.status != 0) != (tt.says != "") || !strings.Contains(got.stderr, tt.says) || tt.says == "" && got.stderr != "" {
			t.Errorf("%s\n\texit %d, %q, want %q", tt.src, got.status, got.stderr, tt.says)
		}
		if checkGcc() && !strings.Contains(tt.says, "holds objects") {
			r := runIn(t, dir, "gcc", "-c", "-o", os.DevNull, "a.c")
			if (r.status != 0) != (tt.says != "") {
				t.Errorf("gcc: %s\n\texit %d\n%s", tt.src, r.status, r.stderr)
			}
		}
	}
}

// TestCopyAttribute: __attribute__((copy(name))) gives what is declared the
// attributes that the declarations of the function or variable name have had
// so far, as gcc 13 does, except those of the symbol itself: weak, visibility,
// alias, always_inline, gnu_inline. The first part looks at the object: the
// section, the binding and the visibility of each copy and the arrays of
// constructors and destructors. The second is what is accepted, with the
// warning if there is one, and the third what is an error. With
// GASTON_CHECK_GCC gcc must make the same object, accept the same
// declarations with the same warnings, and refuse the others except where
// the comment says that it does not. testdata/copy_attr.c runs copies.
func TestCopyAttribute(t *testing.T) {
	bin := driverBin(t)
	const src = `void t_sec(void) __attribute__((section(".text.one")));
void t_ctor(void) __attribute__((constructor));
void t_dtor(void) __attribute__((destructor(200)));
void t_weak(void) __attribute__((weak));
void t_vis(void) __attribute__((visibility("hidden")));
void t_used(void) __attribute__((used));
void t_many(void) __attribute__((cold, noinline, weak, visibility("protected"), section("many"), used));
void t_alias(void) __attribute__((alias("c_sec")));
void c_sec(void) __attribute__((copy(t_sec)));   void c_sec(void) { }
void c_ctor(void) __attribute__((copy(t_ctor))); void c_ctor(void) { }
void c_dtor(void) __attribute__((copy(t_dtor))); void c_dtor(void) { }
void c_weak(void) __attribute__((copy(t_weak))); void c_weak(void) { }
void c_vis(void) __attribute__((copy(t_vis)));   void c_vis(void) { }
static void c_used(void) __attribute__((copy(t_used))); static void c_used(void) { }
static void c_many(void) __attribute__((copy(t_many))); static void c_many(void) { }
void c_alias(void) __attribute__((copy(t_alias))); void c_alias(void) { }
void c_chain(void) __attribute__((copy(c_sec))); void c_chain(void) { }
__attribute__((copy(t_sec))) void c_front(void) { }
void c_late(void) __attribute__((copy(t_weak)));
void t_weak(void) __attribute__((section("late")));
void c_late(void) { }
int v_sec __attribute__((section(".data.one"))) = 1;
int v_weak __attribute__((weak, visibility("hidden"), section("vars"))) = 1;
int w_sec __attribute__((copy(v_sec))) = 2;
int w_weak __attribute__((copy(v_weak))) = 2;
static int w_static __attribute__((copy(v_weak), used)) = 3;
`
	want := map[string]string{
		"c_sec": "GLOBAL DEFAULT .text.one", "c_ctor": "GLOBAL DEFAULT .text", "c_dtor": "GLOBAL DEFAULT .text",
		"c_weak": "GLOBAL DEFAULT .text", "c_vis": "GLOBAL DEFAULT .text", "c_used": "LOCAL DEFAULT .text",
		"c_many": "LOCAL DEFAULT many", "c_alias": "GLOBAL DEFAULT .text", "c_chain": "GLOBAL DEFAULT .text.one",
		"c_front": "GLOBAL DEFAULT .text.one", "c_late": "GLOBAL DEFAULT .text",
		"w_sec": "GLOBAL DEFAULT .data.one", "w_weak": "GLOBAL DEFAULT vars", "w_static": "LOCAL DEFAULT vars",
		"v_sec": "GLOBAL DEFAULT .data.one", "v_weak": "WEAK HIDDEN vars",
		".init_array": "c_ctor", ".fini_array.00200": "c_dtor",
	}
	dir := tree(t, map[string]string{"a.c": src})
	for _, cc := range []string{bin, "gcc"} {
		if cc == "gcc" && !checkGcc() {
			continue
		}
		obj := filepath.Join(dir, filepath.Base(cc)+".o")
		if r := runIn(t, dir, cc, "-c", "-o", obj, "a.c"); r.status != 0 || r.stderr != "" {
			t.Fatalf("%s: exit %d\n%s", cc, r.status, r.stderr)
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
		got := make(map[string]string)
		for _, sym := range syms {
			if _, ok := want[sym.Name]; ok && int(sym.Section) < len(f.Sections) {
				bind := strings.TrimPrefix(elf.ST_BIND(sym.Info).String(), "STB_")
				vis := strings.TrimPrefix(elf.ST_VISIBILITY(sym.Other).String(), "STV_")
				got[sym.Name] = bind + " " + vis + " " + f.Sections[sym.Section].Name
			}
		}
		// The arrays: one pointer each, to the copy.
		for _, sec := range f.Sections {
			if sec.Type != elf.SHT_RELA || !strings.Contains(sec.Name, "_array") {
				continue
			}
			data, err := sec.Data()
			if err != nil || len(data) != 24 {
				t.Errorf("%s: %s has %d bytes (%v)", cc, sec.Name, len(data), err)
				continue
			}
			target := syms[f.ByteOrder.Uint64(data[8:])>>32-1]
			if elf.ST_TYPE(target.Info) == elf.STT_SECTION { // gcc: the section of the function and its offset there
				for _, sym := range syms {
					if elf.ST_TYPE(sym.Info) == elf.STT_FUNC && sym.Section == target.Section && sym.Value == f.ByteOrder.Uint64(data[16:]) {
						target = sym
					}
				}
			}
			got[strings.TrimPrefix(sec.Name, ".rela")] = target.Name
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s:\n\tgot  %v\n\twant %v", cc, got, want)
		}
	}

	const differentKind = "'copy' attribute ignored on a declaration of a different kind than referenced symbol"
	const redeclaration = "'copy' attribute ignored on a redeclaration of the referenced symbol"
	accepted := []struct{ src, warning string }{
		// alignment: of variables, typedef names and members; the strictest counts
		{"int v __attribute__((aligned(64))); int w __attribute__((copy(v))); _Static_assert(_Alignof(w) == 64, \"\");", ""},
		{"int v __attribute__((aligned(64))); int w __attribute__((copy((v)))); _Static_assert(_Alignof(w) == 64, \"\");", ""},
		{"int v __attribute__((aligned(64))); int w __attribute__((__copy__(v))); _Static_assert(_Alignof(w) == 64, \"\");", ""},
		{"int v __attribute__((aligned(64))); int w __attribute__((aligned(16), copy(v))); _Static_assert(_Alignof(w) == 64, \"\");", ""},
		{"int v __attribute__((aligned(16))); int w __attribute__((aligned(64), copy(v))); _Static_assert(_Alignof(w) == 64, \"\");", ""},
		{"int v __attribute__((aligned(64))); typedef int T __attribute__((copy(v))); _Static_assert(_Alignof(T) == 64, \"\");", ""},
		{"int v __attribute__((aligned(64))); struct s { int m __attribute__((copy(v))); }; _Static_assert(_Alignof(struct s) == 64, \"\");", ""},
		{"int v __attribute__((aligned(64))); void f(void) { int a __attribute__((copy(v))); _Static_assert(_Alignof(a) == 64, \"\"); }", ""},
		{"extern int v __attribute__((aligned(64))); int v; int w __attribute__((copy(v))); _Static_assert(_Alignof(w) == 64, \"\");", ""},
		{"int v __attribute__((aligned(64))), w __attribute__((copy(v))); _Static_assert(_Alignof(w) == 64, \"\");", ""},
		{"int v$ __attribute__((aligned(64))), w __attribute__((copy(v$))); _Static_assert(_Alignof(w) == 64, \"\");", ""},
		{"int v\\u00e9 __attribute__((aligned(64))), w __attribute__((copy(vé))); _Static_assert(_Alignof(w) == 64, \"\");", ""},
		// What is no attribute of the declaration is not copied.
		{"typedef int T __attribute__((aligned(64))); T a; int b __attribute__((copy(a))); _Static_assert(_Alignof(b) == 4, \"\");", ""},
		{"_Alignas(64) int v; int w __attribute__((copy(v))); _Static_assert(_Alignof(w) == 4, \"\");", ""},
		{"int a __attribute__((mode(QI))); int b __attribute__((copy(a))); _Static_assert(sizeof b == 4, \"\");", ""},
		{"__thread int v; int w __attribute__((copy(v))) = 1; int *p = &w;", ""},
		// The name is the one in scope.
		{"int v __attribute__((aligned(64))); void h(int v) { int w __attribute__((copy(v))); _Static_assert(_Alignof(w) == 4, \"\"); }", ""},
		{"int v __attribute__((aligned(64))); void h(void) { int v; { int w __attribute__((copy(v))); _Static_assert(_Alignof(w) == 4, \"\"); } }", ""},
		{"int v __attribute__((aligned(64))); void h(void) { extern int v; { int w __attribute__((copy(v))); _Static_assert(_Alignof(w) == 64, \"\"); } }", ""},
		{"void h(void) { int v __attribute__((aligned(64))); } int v; int w __attribute__((copy(v))); _Static_assert(_Alignof(w) == 4, \"\");", ""},
		{"int v __attribute__((aligned(64))); void h(void) { int v __attribute__((aligned(32))); } int w __attribute__((copy(v))); _Static_assert(_Alignof(w) == 64, \"\");", ""},
		// noreturn, and what it conflicts with
		{"void f(void) __attribute__((noreturn)); void g(void) __attribute__((copy(f))); int h(void) { g(); }", ""},
		{"void f(void) __attribute__((const)); void g(void) __attribute__((copy(f), noreturn));", "ignoring attribute 'noreturn' because it conflicts with attribute 'const'"},
		// functions
		{"void f(void) __attribute__((section(\"a\"))); void g(void) __attribute__((section(\"a\"), copy(f)));", ""},
		{"void f(void) __attribute__((section(\"a\"))); void h(void) { void g(void) __attribute__((copy(f))); }", ""},
		{"void f(void) __attribute__((constructor)); void g(void) __attribute__((copy(f))); static void k(void) __attribute__((copy(f))); void g(void) {} static void k(void) {}", ""},
		{"int printf(const char *, ...); int w(const char *, ...) __attribute__((copy(printf)));", ""},
		{"void f(void) __attribute__((constructor)); typedef void T(void) __attribute__((copy(f)));", "'constructor' attribute ignored"},
		// a parameter, a member, and a type, which gets nothing from a variable
		{"void f(int v __attribute__((unused)), int w __attribute__((copy(v))));", ""},
		{"void f(void) __attribute__((constructor)); void g(int p __attribute__((copy(f))));", "'constructor' attribute ignored"},
		{"void f(void) __attribute__((constructor)); struct s { int m __attribute__((copy(f))); };", "'constructor' attribute ignored"},
		{"int v __attribute__((aligned(64))); struct t { int a; } __attribute__((copy(v))); _Static_assert(_Alignof(struct t) == 4, \"\");", ""},
		{"int v __attribute__((aligned(64))); struct __attribute__((copy(v))) t { int a; }; _Static_assert(_Alignof(struct t) == 4, \"\");", ""},
		{"int v __attribute__((aligned(64))); int * __attribute__((copy(v))) p; _Static_assert(__alignof__(p) == 8, \"\");", ""},
		// another kind, and itself
		{"void f(void); int v __attribute__((copy(f)));", differentKind},
		{"int v; void f(void) __attribute__((copy(v)));", differentKind},
		{"void f(void) __attribute__((aligned(64))); void (*p)(void) __attribute__((copy(f)));", differentKind},
		{"void f(void) __attribute__((section(\"a\"))); void (*p)(void) = f; void g(void) __attribute__((copy(p)));", differentKind},
		{"void g(void) __attribute__((section(\"a\"))); void g(void) __attribute__((copy(g))); void g(void) {}", redeclaration},
	}
	for _, tt := range accepted {
		if err, warnings := compileWarnings(t, tt.src+"\n"); err != "" || !strings.Contains(warnings, tt.warning) || tt.warning == "" && warnings != "" {
			t.Errorf("%s\n\tgot error %q, warnings %q, want %q", tt.src, err, warnings, tt.warning)
		}
	}
	// inGcc: "" for an error of gcc's with the same words, else gcc's words,
	// or "accepted" with the reason in the comment.
	refused := []struct{ src, want, inGcc string }{
		{"void g(void) __attribute__((copy(f)));", "'f' undeclared here (not in a function)", ""},
		{"void f(void); void g(void) __attribute__((copy(f$)));", "'f$' undeclared here (not in a function)", ""},
		{"void h(void) { void g(void) __attribute__((copy(zz))); }", "'zz' undeclared (first use in this function)", ""},
		{"int v __attribute__((copy(v)));", "'v' undeclared here (not in a function)", ""},
		{"int w __attribute__((copy(printf)));", "'printf' undeclared here (not in a function)", ""},
		{"__attribute__((copy(f))) void g(void);", "'f' undeclared here (not in a function)", ""},
		{"void f(void); void g(void) __attribute__((copy(f, f)));", "wrong number of arguments specified for 'copy' attribute", ""},
		{"void f(void); void g(void) __attribute__((copy));", "wrong number of arguments specified for 'copy' attribute", ""},
		{"void f(void); void g(void) __attribute__((copy(\"f\")));", "'copy' attribute argument cannot be a string", ""},
		{"void f(void); void g(void) __attribute__((copy(1)));", "'copy' attribute argument cannot be a constant arithmetic expression", ""},
		{"enum { A }; void g(void) __attribute__((copy(A)));", "'copy' attribute argument cannot be a constant arithmetic expression", ""},
		{"typedef int T; void g(void) __attribute__((copy(T)));", "attribute 'copy' is supported only with the name of a function or a variable", "expected expression before 'T'"},
		// What a copied attribute cannot be on, as if it were written there.
		{"int v __attribute__((section(\"x\"))); void f(void) { int a __attribute__((copy(v))); }", "attribute 'section' on 'a', which is not a global symbol", "section attribute cannot be specified for local variables"},
		{"int v __attribute__((section(\"x\"), aligned(64))); typedef int T __attribute__((copy(v)));", "section attribute not allowed for 'T'", ""},
		{"int v __attribute__((section(\"x\"))); struct s { int m __attribute__((copy(v))); };", "section attribute not allowed for 'm'", ""},
		// gcc copies from the declaration that an expression refers to.
		{"int v[2] __attribute__((aligned(64))); int w __attribute__((copy(v[0])));", "attribute 'copy' is supported only with the name of a function or a variable", "accepted"},
		{"int v __attribute__((aligned(64))); int w __attribute__((copy(*&v)));", "attribute 'copy' is supported only with the name of a function or a variable", "accepted"},
		{"void f(void) __attribute__((section(\"a\"))); void g(void) __attribute__((copy(&f)));", "attribute 'copy' is supported only with the name of a function or a variable", "accepted"},
		{"void f(void) __attribute__((section(\"a\"))); void g(void) __attribute__((copy(*f)));", "attribute 'copy' is supported only with the name of a function or a variable", "accepted"},
		{"int v __attribute__((aligned(64))); void f(int p __attribute__((copy(v))));", "alignment may not be specified for 'p'", ""},
	}
	for _, tt := range refused {
		if err, _ := compileWarnings(t, tt.src+"\n"); !strings.Contains(err, tt.want) {
			t.Errorf("%s\n\tgot error %q, want %q", tt.src, err, tt.want)
		}
	}
	if !checkGcc() {
		return
	}
	files := make(map[string]string)
	for i, tt := range accepted {
		files[fmt.Sprintf("a%d.c", i)] = tt.src + "\n"
	}
	for i, tt := range refused {
		files[fmt.Sprintf("r%d.c", i)] = tt.src + "\n"
	}
	dir = tree(t, files)
	for i, tt := range accepted {
		// gcc also warns of "const" on a function that returns void.
		r := runIn(t, dir, "gcc", "-fsyntax-only", fmt.Sprintf("a%d.c", i))
		if r.status != 0 || !strings.Contains(r.stderr, tt.warning) || tt.warning == "" && r.stderr != "" {
			t.Errorf("gcc: %s\n\twant %q\n%s", tt.src, tt.warning, r.stderr)
		}
	}
	for i, tt := range refused {
		r := runIn(t, dir, "gcc", "-fsyntax-only", fmt.Sprintf("r%d.c", i))
		want := tt.inGcc
		if want == "" {
			want = tt.want
		}
		if (r.status == 0) != (want == "accepted") || r.status != 0 && !strings.Contains(r.stderr, want) {
			t.Errorf("gcc: %s\n\texit %d, want %q\n%s", tt.src, r.status, want, r.stderr)
		}
	}
}

// TestSectionConflict: a symbol has one section. Two different ones in one
// declaration are gcc's error; if another declaration gave it one, that one
// stays and the new one is ignored with gcc's warning (the last one won here
// before, in silence). Each row is a program, the section that 'g' is in, and
// the warning or, after "error: ", the error. GASTON_CHECK_GCC asks gcc for
// all three.
func TestSectionConflict(t *testing.T) {
	bin := driverBin(t)
	const ignored = `ignoring attribute 'section ("b")' because it conflicts with previous 'section ("a")'`
	const conflict = "error: section of 'g' conflicts with previous declaration"
	for _, tt := range []struct{ src, section, says string }{
		{`void g(void) __attribute__((section("a"))); void g(void) __attribute__((section("b"))); void g(void) {}`, "a", ignored},
		{`extern int g __attribute__((section("a"))); int g __attribute__((section("b"))) = 1;`, "a", ignored},
		{`int g __attribute__((section("a"))); int g __attribute__((section("b"))) = 1;`, "a", ignored},
		{`static int g __attribute__((section("a"))); static int g __attribute__((section("b"))) = 1; int *p = &g;`, "a", ignored},
		{`void g(void) __attribute__((section("a"))); void h(void) { void g(void) __attribute__((section("b"))); } void g(void) {}`, "a", ignored},
		{`void g(void) __attribute__((section("a"), section("b"))); void g(void) {}`, "", conflict},
		{`void g(void) __attribute__((section("a"))) __attribute__((section("b"))); void g(void) {}`, "", conflict},
		{`int g __attribute__((section("a"), section("b"))) = 1;`, "", conflict},
		{`__attribute__((section("a"))) int g __attribute__((section("b"))) = 1;`, "", conflict},
		{`void g(void) __attribute__((section("a"))); void g(void) __attribute__((section("a"), section("b")));`, "", conflict},
		{`void f(void) { static int g __attribute__((section("a"), section("b"))); }`, "", conflict},
		// through a copy
		{`void f(void) __attribute__((section("a"))); void g(void) __attribute__((section("b"), copy(f)));`, "", conflict},
		{`void f(void) __attribute__((section("a"))); void g(void) __attribute__((copy(f), section("b")));`, "", conflict},
		// gcc takes a copied section in place of the one another declaration gave, and says nothing.
		{`void f(void) __attribute__((section("b"))); void g(void) __attribute__((section("a"))); void g(void) __attribute__((copy(f))); void g(void) {}`, "b", ""},
		{`int v __attribute__((section("b"))) = 1; extern int g __attribute__((section("a"))); extern int g __attribute__((copy(v))); int g = 2;`, "b", ""},
		// no conflict
		{`void g(void) __attribute__((section("a"))); void g(void) __attribute__((section("a"))); void g(void) {}`, "a", ""},
		{`void g(void) __attribute__((section("a"), section("a"))); void g(void) {}`, "a", ""},
		{`int g __attribute__((section("a"))); int g __attribute__((section("a"))) = 1;`, "a", ""},
		{`void g(void) {} void g(void) __attribute__((section("b")));`, "b", ""},
		{`int g = 1; extern int g __attribute__((section("b")));`, "b", ""},
		{`void k(void) __attribute__((section("b"))), g(void) __attribute__((section("a"))); void g(void) {} void k(void) {}`, "a", ""},
		{`void f(void) __attribute__((section("a"))); void g(void) __attribute__((section("a"), copy(f))); void g(void) {}`, "a", ""},
	} {
		dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
		for _, cc := range []string{bin, "gcc"} {
			if cc == "gcc" && !checkGcc() {
				continue
			}
			obj := filepath.Join(dir, filepath.Base(cc)+".o")
			r := runIn(t, dir, cc, "-c", "-o", obj, "a.c")
			says, isError := strings.CutPrefix(tt.says, "error: ")
			if (r.status != 0) != isError || !strings.Contains(r.stderr, says) || says == "" && r.stderr != "" {
				t.Errorf("%s: %s\n\texit %d, %q, want %q", cc, tt.src, r.status, r.stderr, tt.says)
			}
			if isError || r.status != 0 {
				continue
			}
			f, err := elf.Open(obj)
			if err != nil {
				t.Fatal(err)
			}
			syms, err := f.Symbols()
			if err != nil {
				t.Fatal(err)
			}
			for _, sym := range syms {
				if sym.Name == "g" && f.Sections[sym.Section].Name != tt.section {
					t.Errorf("%s: %s\n\t'g' is in %s, want %s", cc, tt.src, f.Sections[sym.Section].Name, tt.section)
				}
			}
			f.Close()
		}
	}
}

// TestStaticLocalSection: the attribute section on a static object of a block.
// On an automatic one it is an error, as in gcc.
func TestStaticLocalSection(t *testing.T) {
	sameAsGcc(t, "testdata/static_local_section.c")
}

// TestEnumAligned: "aligned" after "enum" or after the list of the constants
// says nothing in gcc, about the type or about what is declared with it: an
// enumerated type has the alignment of its integer type. Of "aligned" and
// "packed" on one enum gcc takes the first and ignores the other with a
// warning, so "aligned" first leaves the enum unpacked, also where one is
// spelled [[gnu::a]] and the other __attribute__((a)). Each
// row is a declaration with its assertions and the warning; GASTON_CHECK_GCC
// asks gcc for both.
func TestEnumAligned(t *testing.T) {
	const noAligned = "ignoring attribute 'aligned' because it conflicts with attribute 'packed'"
	const noPacked = "ignoring attribute 'packed' because it conflicts with attribute 'aligned'"
	is := func(typ string, size, align int) string {
		return fmt.Sprintf(" _Static_assert(sizeof(%[1]s) == %[2]d && _Alignof(%[1]s) == %[3]d, \"\");", typ, size, align)
	}
	for _, tt := range []struct{ src, warning string }{
		{"enum e { A } __attribute__((aligned(8))) v;" + is("v", 4, 4) + is("enum e", 4, 4), ""},
		{"enum __attribute__((aligned(8))) e { A } v;" + is("v", 4, 4) + is("enum e", 4, 4), ""},
		{"enum __attribute__((aligned(8))) e { A, B };" + is("enum e", 4, 4), ""},
		{"enum e { A } __attribute__((aligned(2))) v;" + is("v", 4, 4), ""},
		{"enum e { A } __attribute__((aligned)) v;" + is("v", 4, 4), ""},
		{"enum e { A } __attribute__((unused, aligned(8))) v;" + is("v", 4, 4), ""},
		{"enum e { A } __attribute__((aligned(8))) __attribute__((aligned(16))) v;" + is("v", 4, 4), ""},
		{"typedef enum { A } __attribute__((aligned(8))) T; T v;" + is("v", 4, 4) + is("T", 4, 4), ""},
		{"enum e { A } __attribute__((aligned(8))) const v = A;" + is("v", 4, 4), ""},
		{"enum e { A } __attribute__((aligned(8))) f(void);" + is("f()", 4, 4), ""},
		{"enum e { A }; enum __attribute__((aligned(8))) e v;" + is("v", 4, 4), ""},
		// The layout of a structure with such members.
		{"struct s { char c; enum e { A } __attribute__((aligned(8))) m; };" + is("struct s", 8, 4), ""},
		{"struct s { char c; enum { A } __attribute__((aligned(8))) m, n; };" + is("struct s", 12, 4), ""},
		{"typedef enum { A } __attribute__((aligned(8))) T; struct s { char c; T m; };" + is("struct s", 8, 4), ""},
		{"enum e { A } __attribute__((aligned(8))); struct s { char c; enum e m; };" + is("struct s", 8, 4), ""},
		// On what is declared, not on the enum, it says what it says anywhere.
		{"enum e { A } v __attribute__((aligned(8)));" + is("v", 4, 8) + is("enum e", 4, 4), ""},
		{"typedef enum { A } T __attribute__((aligned(8))); T v;" + is("v", 4, 8), ""},
		{"enum e { A }; enum e __attribute__((aligned(8))) v;" + is("v", 4, 8), ""},
		{"__attribute__((aligned(8))) enum e { A } v;" + is("v", 4, 8) + is("enum e", 4, 4), ""},
		{"enum e { A } const __attribute__((aligned(8))) v = A;" + is("v", 4, 8), ""},
		{"struct s { char c; enum { A } m __attribute__((aligned(8))); };" + is("struct s", 16, 8), ""},
		// with "packed": the first of the two counts
		{"enum e { A } __attribute__((packed, aligned(8))) v;" + is("v", 1, 1), noAligned},
		{"enum e { A } __attribute__((aligned(8), packed)) v;" + is("v", 4, 4), noPacked},
		{"enum __attribute__((packed, aligned(4))) e { A, B };" + is("enum e", 1, 1), noAligned},
		{"enum __attribute__((aligned(4), packed)) e { A, B };" + is("enum e", 4, 4), noPacked},
		{"enum __attribute__((aligned(4))) e { A, B } __attribute__((packed));" + is("enum e", 4, 4), noPacked},
		{"enum __attribute__((packed)) e { A, B } __attribute__((aligned(4)));" + is("enum e", 1, 1), noAligned},
		{"enum __attribute__((packed)) e { A, B } __attribute__((aligned(8))) v;" + is("v", 1, 1), noAligned},
		{"enum __attribute__((packed)) __attribute__((aligned(4))) e { A, B };" + is("enum e", 1, 1), noAligned},
		// in brackets, and in both spellings
		{"enum [[gnu::aligned(8)]] e { A } v;" + is("v", 4, 4) + is("enum e", 4, 4), ""},
		{"enum [[gnu::aligned(8)]] { A } v;" + is("v", 4, 4), ""},
		{"struct s { char c; enum [[gnu::aligned(8)]] { A } m; };" + is("struct s", 8, 4), ""},
		{"enum e { A } v [[gnu::aligned(8)]];" + is("v", 4, 8), ""},
		{"enum [[gnu::packed, gnu::aligned(4)]] e { A };" + is("enum e", 1, 1), noAligned},
		{"enum [[gnu::aligned(4), gnu::packed]] e { A };" + is("enum e", 4, 4), noPacked},
		{"enum [[gnu::aligned(4)]] [[gnu::packed]] e { A };" + is("enum e", 4, 4), noPacked},
		{"enum [[gnu::aligned(4)]] __attribute__((packed)) e { A };" + is("enum e", 4, 4), noPacked},
		{"enum [[gnu::packed]] __attribute__((aligned(4))) e { A };" + is("enum e", 1, 1), noAligned},
		{"enum [[gnu::packed]] e { A } __attribute__((aligned(4)));" + is("enum e", 1, 1), noAligned},
		{"enum [[gnu::aligned(4)]] e { A } __attribute__((packed));" + is("enum e", 4, 4), noPacked},
		// Each enum has its own.
		{"enum a { A } __attribute__((aligned(8))) x; enum b { B } __attribute__((packed)) y;" + is("x", 4, 4) + is("y", 1, 1), ""},
		{"enum a { A = sizeof(enum { C } __attribute__((aligned(8)))) } __attribute__((packed)) x;" + is("x", 1, 1), ""},
		{"enum a { A = sizeof(enum [[gnu::aligned(8)]] { C }) } __attribute__((packed)) x;" + is("x", 1, 1), ""},
	} {
		if err, warnings := compileWarnings(t, tt.src+"\n"); err != "" || !strings.Contains(warnings, tt.warning) || tt.warning == "" && warnings != "" {
			t.Errorf("%s\n\tgot error %q, warnings %q, want %q", tt.src, err, warnings, tt.warning)
		}
		if !checkGcc() {
			continue
		}
		dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
		if r := runIn(t, dir, "gcc", "-fsyntax-only", "a.c"); r.status != 0 || !strings.Contains(r.stderr, tt.warning) || tt.warning == "" && r.stderr != "" {
			t.Errorf("gcc: %s\n\twant %q\n%s", tt.src, tt.warning, r.stderr)
		}
	}
}

// TestIgnoredAttributeOptions: the warning of an ignored attribute is gcc's
// -Wattributes, and the one of an ignored asm label has no name: -w and
// -Werror are all that change it. With GASTON_CHECK_GCC gcc must agree on
// whether each compiles.
func TestIgnoredAttributeOptions(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"attr.c": "int v __attribute__((constructor));\nstruct __attribute__((destructor)) s { int a; };\n",
		"asm.c":  "int f(void) { int x __asm__(\"foo\") = 1; return x; }\n",
	})
	for _, tt := range []struct {
		file, opts     string
		fails, warning bool
	}{
		{"attr.c", "", false, true}, {"attr.c", "-w", false, false}, {"attr.c", "-Wno-attributes", false, false},
		{"attr.c", "-Werror", true, false}, {"attr.c", "-Werror=attributes", true, false},
		{"attr.c", "-Werror -Wno-error=attributes", false, true}, {"attr.c", "-Werror -Wno-attributes", false, false},
		{"attr.c", "-pedantic-errors", false, true}, {"attr.c", "-Werror -w", false, false},
		{"asm.c", "", false, true}, {"asm.c", "-w", false, false}, {"asm.c", "-Werror", true, false},
		{"asm.c", "-Wno-attributes", false, true}, {"asm.c", "-Werror=attributes", false, true},
		{"asm.c", "-pedantic-errors", false, true}, {"asm.c", "-std=c99 -pedantic-errors", false, true},
	} {
		args := append(strings.Fields(tt.opts), "-c", "-o", "/dev/null", tt.file)
		got := runIn(t, dir, bin, args...)
		if (got.status != 0) != tt.fails || strings.Contains(got.stderr, "warning:") != tt.warning {
			t.Errorf("%s %q: status %d, want failure %v, warning %v\n%s", tt.file, tt.opts, got.status, tt.fails, tt.warning, got.stderr)
		}
		if checkGcc() {
			if gcc := runIn(t, dir, "gcc", args...); (gcc.status != 0) != tt.fails || strings.Contains(gcc.stderr, "warning:") != tt.warning {
				t.Errorf("%s %q: gcc: status %d, want failure %v, warning %v\n%s", tt.file, tt.opts, gcc.status, tt.fails, tt.warning, gcc.stderr)
			}
		}
	}
}

// localObjects lists the variables with internal linkage that the object obj
// defines, each with its section.
func localObjects(t *testing.T, obj string) []string {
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
		typ := elf.ST_TYPE(s.Info)
		if elf.ST_BIND(s.Info) != elf.STB_LOCAL || typ != elf.STT_OBJECT && typ != elf.STT_TLS || int(s.Section) >= len(f.Sections) ||
			strings.HasPrefix(s.Name, "$") { // a mapping symbol
			continue
		}
		out = append(out, s.Name+" "+f.Sections[s.Section].Name)
	}
	sort.Strings(out)
	return out
}

// TestStaticLocalAsmLabel: an asm label on a static variable of a function
// names its symbol, which is a local one in the section of the variable, as
// in gcc's object. Two definitions of one symbol are an error: gcc leaves that
// to the assembler ("symbol `sx' is already defined"). A label on a typedef
// names nothing.
func TestStaticLocalAsmLabel(t *testing.T) {
	for _, tt := range []struct{ src, want string }{
		{"int f(void) { static int x __asm__(\"sx\"); return ++x; }", "sx .bss"},
		{"int f(void) { static int x __asm__(\"sx\") = 3; return ++x; }\nextern int sx;\nint g(void) { return sx; }", "sx .data"},
		{"int f(void) { static int x __asm__(\"sx\"); { static int x __asm__(\"sy\") = 3; x++; } return ++x; }", "sx .bss, sy .data"},
		{"int f(void) { static int x __asm__(\"sx\"), y __asm__(\"sy\"); return ++x + ++y; }", "sx .bss, sy .bss"},
		{"int f(void) { static const char s[] __asm__(\"str\") = \"abc\"; return s[0]; }", "str .rodata"},
		{"int f(void) { static __thread int t __asm__(\"tls\") = 1; return ++t; }", "tls .tdata"},
		{"int f(void) { static int x __asm__(\"sx\"); return ++x; }\nint g(void) { static int x __asm__(\"sy\"); return ++x; }", "sx .bss, sy .bss"},
		{"static inline int f(void) { static int x __asm__(\"sx\"); return ++x; }\nint g(void) { return f(); }", "sx .bss"},
		{"typedef int T __asm__(\"t\");\nstatic T v __asm__(\"tv\");\nint f(void) { typedef T U __asm__(\"\"); static U w __asm__(\"tw\") = 1; return v + w; }", "tv .bss, tw .data"},
		// one symbol defined twice
		{"int f(void) { static int x __asm__(\"sx\"); return ++x; }\nint g(void) { static int y __asm__(\"sx\"); return ++y; }", "test.c:2: asm label: 'sx' is defined twice"},
		{"int f(void) { static int x __asm__(\"sx\"); return ++x; }\nint sx;", "test.c:1: asm label: 'sx' is defined twice"},
		{"int f(void) { static int x __asm__(\"f\"); return ++x; }", "test.c:1: asm label: 'f' is defined twice"},
		{"int x __asm__(\"f\") = 1;\nint f(void) { return x; }", "test.c:2: asm label: 'f' is defined twice"},
		{"int g(void) __asm__(\"v\");\nint v = 1;\nint g(void) { return v; }", "test.c:3: asm label: 'v' is defined twice"},
		{"int f(void) { static int x __asm__(\"\"); return ++x; }", "test.c:1: asm label of 'x' is empty"},
	} {
		isError := strings.HasPrefix(tt.want, "test.c:")
		dir := t.TempDir()
		srcFile, obj := filepath.Join(dir, "test.c"), filepath.Join(dir, "test.o")
		if err := os.WriteFile(srcFile, []byte(tt.src+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		stderr, err := quietly(t, func() (err error) {
			defer func() { // the code generator reports with a panic
				r := recover()
				if late, ok := r.(layoutError); ok {
					err = late
				} else if r != nil {
					panic(r)
				}
			}()
			return compileObjPath(srcFile, obj, nil)
		})
		switch {
		case isError:
			// the file is test.c in a directory of its own
			if said := fmt.Sprint(stderr, err); err == nil || !strings.Contains(said, "/"+tt.want) {
				t.Errorf("%s\n\tgot error %q, want %q", tt.src, said, tt.want)
			}
		case err != nil:
			t.Errorf("%s: %v\n%s", tt.src, err, stderr)
		default:
			if got := strings.Join(localObjects(t, obj), ", "); got != tt.want {
				t.Errorf("%s\n\tgot  %s\n\twant %s", tt.src, got, tt.want)
			}
		}
		if !checkGcc() {
			continue
		}
		ref := filepath.Join(dir, "gcc.o")
		out, err := exec.Command("gcc", "-w", "-O0", "-c", "-o", ref, srcFile).CombinedOutput()
		switch {
		case isError && err == nil:
			t.Errorf("%s\n\tgcc accepts it", tt.src)
		case isError:
		case err != nil:
			t.Errorf("%s\n\tgcc: %v\n%s", tt.src, err, out)
		default:
			if got := strings.Join(localObjects(t, ref), ", "); got != tt.want {
				t.Errorf("%s\n\tgcc  %s\n\twant %s", tt.src, got, tt.want)
			}
		}
	}
}

// allRefusedAttrs are the attributes that are an error, those of the target too.
func allRefusedAttrs() map[string]bool {
	set := maps.Clone(unsupportedAttrs)
	for name := range tgt.front.attributes() {
		set[name] = true
	}
	return set
}

// withAttrArgs returns the attribute name, in either spelling, with the
// least number of arguments that gcc takes for it.
func withAttrArgs(name string) string {
	bare := name
	if n := len(name); n > 4 && strings.HasPrefix(name, "__") && strings.HasSuffix(name, "__") {
		bare = name[2 : n-2]
	}
	return name + []string{"", "(1)", "(1, 2)", "(1, 2, 3)"}[attrLimits(bare)[0]]
}

// TestAttributeArity: an attribute of gaston's tables with a number of
// arguments that gcc does not take for it is gcc's error, "wrong number of
// arguments specified for 'x' attribute": for the attributes that gaston acts
// on, the ones it drops and the ones it refuses alike, and wherever the
// attribute is. Each is tried with 0 to 4 arguments; GASTON_CHECK_GCC asks
// gcc 13 the same 520 questions.
func TestAttributeArity(t *testing.T) {
	names := append(sortedNames(ignoredAttrs, allRefusedAttrs()), "mode", "vector_size")
	for n := range attrKinds {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) != 16+8+78+2 {
		t.Errorf("%d attributes", len(names))
	}
	for n := range attrArgs {
		if _, own := attrKinds[n]; !own && !ignoredAttrs[n] && !refusedAttr(n) && n != "mode" && n != "vector_size" {
			t.Errorf("attrArgs has %s, which is in no table", n)
		}
	}
	args := []string{"", "(1)", "(1, 2)", "(1, 2, 3)", "(1, 2, 3, 4)"}
	wrong := func(name string) string { return "wrong number of arguments specified for '" + name + "' attribute" }
	files := make(map[string]string)
	refused := make(map[string]bool)
	var order []string
	for i, name := range names {
		limits := attrLimits(name)
		for n, a := range args {
			src := fmt.Sprintf("void f(void) __attribute__((%s%s));\n", name, a)
			file := fmt.Sprintf("n%d_%d.c", i, n)
			files[file], refused[file] = src, n < limits[0] || limits[1] >= 0 && n > limits[1]
			order = append(order, file)
			if err, _ := compileWarnings(t, src); strings.Contains(err, wrong(name)) != refused[file] {
				t.Errorf("%s\tgot error %q, refused for the number: %v", src, err, refused[file])
			}
		}
	}
	// The number comes first and counts everywhere: on a variable, a type, a
	// parameter, a member, in either spelling. "()" is no argument; a comma
	// in a string or in parentheses separates nothing; an unknown attribute
	// has no number.
	rows := []struct{ src, name string }{
		{"void f(void) __attribute__((__noinline__(\"x\")));", "noinline"},
		{"void f(void) __attribute__((format(\"x\")));", "format"},
		{"void f(void) __attribute__((noinline(1), noreturn(2)));", "noinline"},
		{"int v __attribute__((aligned(8, 16)));", "aligned"},
		{"int v __attribute__((section(\"a\", \"b\")));", "section"},
		{"int v __attribute__((section));", "section"},
		{"int v __attribute__((weak(1)));", "weak"},
		{"struct s { int m; } __attribute__((packed(1)));", "packed"},
		{"struct __attribute__((packed(1))) s { int m; };", "packed"},
		{"enum e { A } __attribute__((packed(1)));", "packed"},
		{"struct s { int m __attribute__((unused(1))); };", "unused"},
		{"void f(int x __attribute__((unused(1))));", "unused"},
		{"void f(void) { int x __attribute__((cleanup)); }", "cleanup"},
		{"typedef int T __attribute__((deprecated(\"a\", \"b\")));", "deprecated"},
		{"int v __attribute__((alias(\"a,b\", (1, 2))));", "alias"},
		{"__attribute__((visibility)) int v;", "visibility"},
		{"int v __attribute__((vector_size));", "vector_size"},
		{"union u { int *p; } __attribute__((transparent_union(1)));", "transparent_union"},
		{"int v __attribute__((mode));", "mode"},
		{"void f(void) __attribute__((noinline()));", ""},
		{"int v __attribute__((aligned()));", ""},
		{"struct s { char c; int i; } __attribute__((packed())); _Static_assert(sizeof(struct s) == 5, \"\");", ""},
		{"int v __attribute__((section(\"a,b\")));", ""},
		{"int v __attribute__((aligned(_Generic(1, int: 8, default: 16))));", ""},
		{"void f(int *, int *, int *, int *, int *) __attribute__((nonnull(1, 2, 3, 4, 5)));", ""},
		{"int f(const char *, ...) __attribute__((format(printf, 1, 2)));", ""},
	}
	for i, tt := range rows {
		file := fmt.Sprintf("r%d.c", i)
		files[file], refused[file] = tt.src+"\n", tt.name != ""
		order = append(order, file)
		if err, _ := compileWarnings(t, tt.src+"\n"); tt.name == "" && err != "" || tt.name != "" && !strings.Contains(err, wrong(tt.name)) {
			t.Errorf("%s\n\tgot error %q", tt.src, err)
		}
	}
	if err, warnings := compileWarnings(t, "void f(void) __attribute__((bogus(1, 2, 3)));\n"); err != "" || !strings.Contains(warnings, "'bogus' attribute directive ignored") {
		t.Errorf("an unknown attribute with arguments: error %q, warnings %q", err, warnings)
	}
	if !checkGcc() {
		return
	}
	dir := tree(t, files)
	for _, file := range order {
		r := runIn(t, dir, "gcc", "-fsyntax-only", file)
		if strings.Contains(r.stderr, "wrong number of arguments specified for") != refused[file] || refused[file] && r.status == 0 {
			t.Errorf("gcc: %s\texit %d, refused for the number here: %v\n%s", files[file], r.status, refused[file], r.stderr)
		}
	}
}

// TestAttributeDeclaresNothing: an attribute among the specifiers of a
// declaration that declares nothing says nothing: gcc has its warning for
// the declaration, where it has one, and no error. (On the struct, union or
// enum specifier itself an attribute is about the type: TestPackedEnum and
// TestAttrErrors.) GASTON_CHECK_GCC asks gcc.
func TestAttributeDeclaresNothing(t *testing.T) {
	const useless = "warning: useless type name in empty declaration"
	tests := []struct{ src, warning string }{
		{"__attribute__((aligned(8))) int;", useless},
		{"int __attribute__((aligned(8)));", useless},
		{"__attribute__((weak)) int;", useless},
		{"__attribute__((section(\"x\"))) int;", useless},
		{"__attribute__((no_instrument_function)) int;", useless},
		{"typedef int T; __attribute__((aligned(8))) T;", useless},
		{"void f(void) { __attribute__((aligned(8))) int; }", useless},
		{"struct s { __attribute__((aligned(8))) int; };", "warning: declaration does not declare anything"},
		// The attribute is not the type's: its alignment and size stay.
		{"__attribute__((aligned(8))) struct s { char c; }; _Static_assert(_Alignof(struct s) == 1, \"\");", ""},
		{"__attribute__((aligned(8))) union u { char c; }; _Static_assert(_Alignof(union u) == 1, \"\");", ""},
		{"__attribute__((aligned(8))) enum e { A }; _Static_assert(_Alignof(enum e) == 4, \"\");", ""},
		{"__attribute__((aligned(8))) struct t;", ""},
		{"__attribute__((weak)) struct s { char c; };", ""},
		{"__attribute__((section(\"x\"))) struct s { char c; };", ""},
		{"__attribute__((alias(\"x\"))) struct s;", ""},
		{"void f(void) { __attribute__((aligned(8))) struct s { char c; }; _Static_assert(_Alignof(struct s) == 1, \"\"); }", ""},
		// An unnamed member has no declarator either; after its brace the
		// attribute is the type's.
		{"struct s { char c; __attribute__((aligned(16))) struct { int a; }; }; _Static_assert(_Alignof(struct s) == 4 && sizeof(struct s) == 8, \"\");", ""},
		{"struct s { char c; __attribute__((aligned(16))) union { int a; }; }; _Static_assert(_Alignof(struct s) == 4 && sizeof(struct s) == 8, \"\");", ""},
		{"struct s { char c; struct { int a; } __attribute__((aligned(16))); }; _Static_assert(_Alignof(struct s) == 16 && sizeof(struct s) == 32, \"\");", ""},
		{"struct s { char c; __attribute__((packed)) struct { int a; }; }; _Static_assert(_Alignof(struct s) == 4 && sizeof(struct s) == 8, \"\");", ""},
		{"struct s { char c; __attribute__((packed)) union { int a; long b; }; }; _Static_assert(_Alignof(struct s) == 8 && sizeof(struct s) == 16, \"\");", ""},
		{"struct s { char c; __attribute__((packed, aligned(2))) struct { int a; }; }; _Static_assert(_Alignof(struct s) == 4 && sizeof(struct s) == 8, \"\");", ""},
		{"struct s { char c; struct { int a; } __attribute__((packed)); }; _Static_assert(_Alignof(struct s) == 1 && sizeof(struct s) == 5, \"\");", ""},
		{"struct s { char c; struct __attribute__((packed)) { int a; }; }; _Static_assert(_Alignof(struct s) == 1 && sizeof(struct s) == 5, \"\");", ""},
		{"struct s { char c; __attribute__((packed)) struct { int a; } m; }; _Static_assert(_Alignof(struct s) == 1 && sizeof(struct s) == 5, \"\");", ""},
		{"struct __attribute__((packed)) s { char c; struct { int a; }; }; _Static_assert(_Alignof(struct s) == 1 && sizeof(struct s) == 5, \"\");", ""},
		{"struct s { char c; _Alignas(16) struct { int a; }; }; _Static_assert(_Alignof(struct s) == 16 && sizeof(struct s) == 32, \"\");", ""},
	}
	files := make(map[string]string)
	for i, tt := range tests {
		files[fmt.Sprintf("r%d.c", i)] = tt.src + "\n"
		err, warnings := compileWarnings(t, tt.src+"\n")
		if err != "" || tt.warning == "" && warnings != "" || !strings.Contains(warnings, tt.warning) || strings.Count(warnings, "\n") > 1 {
			t.Errorf("%s\n\tgot error %q, warnings %q, want the warning %q", tt.src, err, warnings, tt.warning)
		}
	}
	if !checkGcc() {
		return
	}
	dir := tree(t, files)
	for i, tt := range tests {
		r := runIn(t, dir, "gcc", "-fsyntax-only", fmt.Sprintf("r%d.c", i))
		if r.status != 0 || tt.warning == "" && r.stderr != "" || !strings.Contains(r.stderr, tt.warning) || strings.Count(r.stderr, "warning:") > 1 {
			t.Errorf("gcc: %s\n\texit %d, want the warning %q\n%s", tt.src, r.status, tt.warning, r.stderr)
		}
	}
}

// TestWeakMustBePublic: "weak" on a name that other files cannot see is
// gcc's error: on a static variable or function, on a variable of a function
// that is not extern, and on a redeclaration of what was static.
// GASTON_CHECK_GCC asks gcc.
func TestWeakMustBePublic(t *testing.T) {
	public := func(name string) string { return "weak declaration of '" + name + "' must be public" }
	static := func(name string) string {
		return "weak declaration of '" + name + "' being applied to a already existing, static definition"
	}
	tests := []struct{ src, want string }{
		{"static int s __attribute__((weak));", public("s")},
		{"static int s __attribute__((weak)) = 1;", public("s")},
		{"static void f(void) __attribute__((weak));", public("f")},
		{"__attribute__((weak)) static void f(void) { }", public("f")},
		{"static int __attribute__((weak)) s, t;", public("s")},
		{"static int s, t __attribute__((weak));", public("t")},
		{"void g(void) { static int s __attribute__((weak)); }", public("s")},
		{"void g(void) { int a __attribute__((weak)); }", public("a")},
		{"void g(void) { for (int a __attribute__((weak)) = 0; a; ) ; }", public("a")},
		{"static int s; extern int s __attribute__((weak));", static("s")},
		{"static void f(void); void f(void) __attribute__((weak));", static("f")},
		{"int s __attribute__((weak));", ""},
		{"extern int s __attribute__((weak)); int s = 1;", ""},
		{"void f(void) __attribute__((weak)); void f(void) { }", ""},
		{"void g(void) { extern int e __attribute__((weak)); extern void f(void) __attribute__((weak)); }", ""},
		{"static int s; int t __attribute__((weak));", ""},
	}
	files := make(map[string]string)
	for i, tt := range tests {
		files[fmt.Sprintf("r%d.c", i)] = tt.src + "\n"
		if err, _ := compileWarnings(t, tt.src+"\n"); tt.want == "" && err != "" || !strings.Contains(err, tt.want) {
			t.Errorf("%s\n\tgot error %q, want %q", tt.src, err, tt.want)
		}
	}
	if !checkGcc() {
		return
	}
	dir := tree(t, files)
	for i, tt := range tests {
		r := runIn(t, dir, "gcc", "-fsyntax-only", "-Wno-unused", fmt.Sprintf("r%d.c", i))
		if (r.status == 0) != (tt.want == "") || !strings.Contains(r.stderr, tt.want) {
			t.Errorf("gcc: %s\n\texit %d, want %q\n%s", tt.src, r.status, tt.want, r.stderr)
		}
	}
}
