package main

import (
	"cmp"
	"debug/macho"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// macattr_test.go: what else an object file for macOS says (GAST-151):
// constructors and destructors, the sections that a program names, weak
// references, symbols for the program only, symbols that a linker keeps,
// tentative definitions, and what Mach-O has no way to say.
//
// The program is testdata/mac/attr_main.c with attr_other.c, and prints
// attr.want: on Linux too, compiled by gcc, by clang and by gaston, where
// only the names of the sections are others.
//
// On Linux the object files are read beside clang's: the same sections with
// the same flags, the same symbols, the constructors in the same order, and
// the destructors registered in the same order. TestMacOSLinkPrograms links
// them, with clang's in each direction, by gaston's linker and by LLVM's. On
// a Mac the program runs, each file compiled by gaston and by clang, linked
// by the cc of the Mac and by gaston.

var macAttrSources = []string{"testdata/mac/attr_main.c", "testdata/mac/attr_other.c"}

// ownLabel is a symbol that a compiler made for itself: ltmp3 of clang, l_.str3
// of gaston.
var ownLabel = regexp.MustCompile(`^(ltmp\d+|l_.*)$`)

// attrSymbols says of each symbol of the program what "nm -m" says of it,
// with whether a linker is to keep it. A static variable of a function is
// under the name that gaston gives it (clangStatic).
func attrSymbols(f *macho.File) map[string]string {
	kinds := machoKinds(f)
	for _, s := range f.Symtab.Syms {
		kind := kinds[s.Name]
		delete(kinds, s.Name)
		if ownLabel.MatchString(s.Name) {
			continue
		}
		if s.Type&0x0e == 0 && s.Value != 0 {
			kind = strings.Replace(kind, "(undefined)", "(common)", 1)
		}
		if s.Desc&machoNoDeadStrip != 0 {
			kind += " [no dead strip]"
		}
		kinds[clangStatic.ReplaceAllString(s.Name, "___static_${1}_$2")] = kind
	}
	return kinds
}

// attrSections is the flags of each section, but for those of the unwinder:
// gaston's frames need the second one, and clang's here do not
// (machounwind.go).
func attrSections(f *macho.File) map[string]string {
	secs := map[string]string{}
	for _, s := range f.Sections {
		if s.Seg != "__LD" && s.Name != "__eh_frame" {
			secs[s.Seg+","+s.Name] = fmt.Sprintf("%#x", s.Flags)
		}
	}
	return secs
}

// relocsOf is the relocations of a section from the lowest address up, each
// with the symbol that it names.
func relocsOf(t *testing.T, f *macho.File, sec *macho.Section) (relocs []macho.Reloc, names []string) {
	t.Helper()
	relocs = slices.Clone(sec.Relocs)
	slices.SortStableFunc(relocs, func(a, b macho.Reloc) int { return cmp.Compare(a.Addr, b.Addr) })
	for _, r := range relocs {
		name := ""
		switch {
		case r.Type == machoRelAddend:
		case !r.Extern || int(r.Value) >= len(f.Symtab.Syms):
			t.Errorf("%s: the relocation at %#x names no symbol", sec.Name, r.Addr)
		default:
			name = f.Symtab.Syms[r.Value].Name
		}
		names = append(names, name)
	}
	return relocs, names
}

// constructorsOf is the functions that the file has the system call at the
// start, in the order of the calls.
func constructorsOf(t *testing.T, f *macho.File) []string {
	t.Helper()
	sec := f.Section("__mod_init_func")
	if sec == nil {
		return nil
	}
	relocs, names := relocsOf(t, f, sec)
	if uint64(len(relocs))*8 != sec.Size {
		t.Errorf("__mod_init_func has %d bytes and %d relocations: each word is the address of a function", sec.Size, len(relocs))
	}
	for i, r := range relocs {
		if r.Type != machoRelUnsigned || r.Len != 3 || uint64(r.Addr) != uint64(i)*8 {
			t.Errorf("__mod_init_func: the relocation %d is %+v, want an address of 8 bytes at %d", i, r, i*8)
		}
	}
	return names
}

// registeredBy is the destructors that each function of __TEXT,__StaticInit
// registers, in the order of the calls: the functions whose addresses it
// takes.
func registeredBy(t *testing.T, f *macho.File) map[string][]string {
	t.Helper()
	sec := f.Section("__StaticInit")
	if sec == nil {
		return nil
	}
	type start struct {
		name string
		at   uint64
	}
	var starts []start
	for _, s := range f.Symtab.Syms {
		if s.Type&0x0e == 0x0e && f.Sections[s.Sect-1] == sec && !ownLabel.MatchString(s.Name) {
			starts = append(starts, start{s.Name, s.Value - sec.Addr})
		}
	}
	slices.SortFunc(starts, func(a, b start) int { return cmp.Compare(a.at, b.at) })
	by := map[string][]string{}
	relocs, names := relocsOf(t, f, sec)
	for i, r := range relocs {
		if r.Type != machoRelPage21 && r.Type != machoRelGotPage21 || names[i] == "___dso_handle" {
			continue
		}
		in := ""
		for _, s := range starts {
			if s.at <= uint64(r.Addr) {
				in = s.name
			}
		}
		by[in] = append(by[in], names[i])
	}
	return by
}

// clangObject compiles src with clang for macOS and reads the object file.
func clangObject(t *testing.T, dir, src string, args ...string) *macho.File {
	t.Helper()
	obj := filepath.Join(dir, "clang.o")
	clangMachO(t, src, obj, args...)
	f, err := macho.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// TestMacOSAttrObject: the object files of the program beside clang's.
func TestMacOSAttrObject(t *testing.T) {
	llvmTool(t, "clang")
	for _, src := range macAttrSources {
		t.Run(filepath.Base(src), func(t *testing.T) {
			dir := t.TempDir()
			abs, err := filepath.Abs(src)
			if err != nil {
				t.Fatal(err)
			}
			f, _ := machoObject(t, dir, "-w", abs)
			cf := clangObject(t, dir, abs)

			diffMaps(t, "sections and their flags (gaston's, clang's)", attrSections(f), attrSections(cf))
			diffMaps(t, "symbols (gaston's, clang's)", attrSymbols(f), attrSymbols(cf))
			if got, want := constructorsOf(t, f), constructorsOf(t, cf); !slices.Equal(got, want) || len(got) == 0 {
				t.Errorf("the constructors are\n%v\nand clang's\n%v", got, want)
			}
			got, want := registeredBy(t, f), registeredBy(t, cf)
			if len(got) == 0 {
				t.Error("no function registers a destructor")
			}
			for name := range want {
				if !slices.Equal(got[name], want[name]) {
					t.Errorf("%s registers %v, and clang's %v", name, got[name], want[name])
				}
			}
			if len(got) != len(want) {
				t.Errorf("%d functions register destructors, and %d of clang's", len(got), len(want))
			}
		})
	}
}

// TestMacOSAttrOrder: a file's constructors are in the order of their
// priorities and, within one, of the file, with the function that registers
// the destructors of a priority after them; a destructor of a later place in
// the file is registered later, so that it runs earlier. A function inside
// another one can be either.
func TestMacOSAttrOrder(t *testing.T) {
	dir := tree(t, map[string]string{"a.c": `
__attribute__((destructor)) void d_plain(void) {}
__attribute__((constructor)) void c_plain(void) {}
__attribute__((constructor(65534))) void c_before_plain(void) {}
__attribute__((destructor(7))) static void d_seven(void) {}
__attribute__((constructor(7))) void c_seven(void) {}
__attribute__((constructor(0))) void c_first(void) {}
__attribute__((destructor(7))) void d_seven_again(void) {}
__attribute__((constructor, destructor)) void both(void) {}
void outer(void) {
	__attribute__((destructor(7))) void inner(void) {}
}
`})
	f, _ := machoObject(t, dir, "-w", "a.c")
	want := []string{"_c_first", "_c_seven", "___GLOBAL_init_7", "_c_before_plain", "_c_plain", "_both", "___GLOBAL_init_65535"}
	if got := constructorsOf(t, f); !slices.Equal(got, want) {
		t.Errorf("the constructors are\n%v, want\n%v", got, want)
	}
	registered := registeredBy(t, f)
	inner := ""
	for _, s := range f.Symtab.Syms {
		if strings.Contains(s.Name, "inner") {
			inner = s.Name
		}
	}
	for name, want := range map[string][]string{
		"___GLOBAL_init_7":     {"_d_seven", "_d_seven_again", inner},
		"___GLOBAL_init_65535": {"_d_plain", "_both"},
	} {
		if !slices.Equal(registered[name], want) || inner == "" {
			t.Errorf("%s registers %v, want %v", name, registered[name], want)
		}
	}
	kinds := attrSymbols(f)
	for name, want := range map[string]string{
		"___GLOBAL_init_7": "(__TEXT,__StaticInit) non-external", "___cxa_atexit": "(undefined) external",
		"___dso_handle": "(undefined) external",
	} {
		if kinds[name] != want {
			t.Errorf("%s is %q, want %q", name, kinds[name], want)
		}
	}
	if s := f.Section("__mod_init_func"); s == nil || s.Seg != "__DATA" || s.Flags != machoSecModInit || s.Align != 3 {
		t.Errorf("__mod_init_func is %+v, want one of __DATA with the type of constructors, aligned to 8", s)
	}
	if f.Section("__mod_term_func") != nil {
		t.Error("the file has __mod_term_func: destructors are registered, and not listed")
	}
}

// TestMacOSSectionNames: the name that a program gives a section, as clang
// reads it; and what clang refuses, refused in its words.
func TestMacOSSectionNames(t *testing.T) {
	bin := driverBin(t)
	hasClang := llvmToolOrNone("clang") != ""
	for _, tt := range []struct {
		spec, seg, name string
		flags           uint32
		zero            bool // what is put there has no value
	}{
		{spec: "__DATA,__mine", seg: "__DATA", name: "__mine"},
		{spec: " __DATA , __mine ", seg: "__DATA", name: "__mine"},
		{spec: "__DATA,__mine,regular,no_dead_strip", seg: "__DATA", name: "__mine", flags: 0x10000000},
		{spec: "__DATA,__mine,regular,no_dead_strip+live_support", seg: "__DATA", name: "__mine", flags: 0x18000000},
		{spec: "__DATA,__mine,,no_dead_strip", seg: "__DATA", name: "__mine"}, // attributes of no type say nothing
		{spec: "__DATA,__mine,regular,", seg: "__DATA", name: "__mine"},
		{spec: "__DATA,__mine,cstring_literals", seg: "__DATA", name: "__mine", flags: machoSecCStrings},
		{spec: "__DATA_1234567890123,__mine", seg: "__DATA_123456789", name: "__mine"}, // a segment that is too long is cut
		{spec: "__DATA,__1234567890123x", seg: "__DATA", name: "__1234567890123x"},
		{spec: "__DATA,__mine,zerofill", seg: "__DATA", name: "__mine", flags: machoSecZerofill, zero: true},
		// The sections that a compiler for macOS has itself are of their
		// types without the program saying so, and what the program puts
		// there is with what the compiler does.
		{spec: "__DATA,__data", seg: "__DATA", name: "__data"},
		{spec: "__DATA,__bss", seg: "__DATA", name: "__bss", flags: machoSecZerofill, zero: true},
		{spec: "__TEXT,__cstring", seg: "__TEXT", name: "__cstring", flags: machoSecCStrings},
		{spec: "__DATA,__mod_init_func", seg: "__DATA", name: "__mod_init_func", flags: machoSecModInit},
		{spec: "__DATA,__mod_term_func", seg: "__DATA", name: "__mod_term_func", flags: machoSecModTerm},
	} {
		t.Run(tt.spec, func(t *testing.T) {
			value := " = 1"
			if tt.zero {
				value = ""
			}
			// With one of each thing that the compiler has a section for.
			src := fmt.Sprintf("int v __attribute__((section(%q)))%s;\nint plain = 2;\nstatic int zeroed;\nconst char *text = \"text\";\n"+
				"__attribute__((constructor)) static void start(void) { zeroed = 1; }\n", tt.spec, value)
			dir := tree(t, map[string]string{"a.c": src})
			f, _ := machoObject(t, dir, "a.c")
			find := func(f *macho.File) string {
				for _, s := range f.Symtab.Syms {
					if s.Name == "_v" && s.Sect > 0 {
						sec := f.Sections[s.Sect-1]
						return fmt.Sprintf("%s,%s flags %#x", sec.Seg, sec.Name, sec.Flags)
					}
				}
				return "nowhere"
			}
			want := fmt.Sprintf("%s,%s flags %#x", tt.seg, tt.name, tt.flags)
			if got := find(f); got != want {
				t.Errorf("v is in %s, want %s", got, want)
			}
			if hasClang {
				if got := find(clangObject(t, dir, filepath.Join(dir, "a.c"))); got != want {
					t.Errorf("clang has v in %s, and the test wants %s", got, want)
				}
			}
			names := map[string]int{}
			for _, s := range f.Sections {
				names[s.Seg+","+s.Name]++
			}
			for name, n := range names {
				if n != 1 {
					t.Errorf("the file has %d sections %s", n, name)
				}
			}
		})
	}

	const notValid = "argument to 'section' attribute is not valid for this target: mach-o section specifier "
	for _, tt := range []struct {
		src, want  string
		gastonOnly bool // clang takes it, or refuses it in other words
	}{
		{`int v __attribute__((section(".mine"))) = 1;`, notValid + "requires a segment and section separated by a comma", false},
		{`int v __attribute__((section("__DATA"))) = 1;`, notValid + "requires a segment and section separated by a comma", false},
		{`int v __attribute__((section("__DATA,"))) = 1;`, notValid + "requires a segment and section separated by a comma", false},
		{`int v __attribute__((section("__DATA,__12345678901234567"))) = 1;`, notValid + "requires a section whose length is between 1 and 16 characters", false},
		{`int v __attribute__((section("__DATA,__x,bogus"))) = 1;`, notValid + "uses an unknown section type", false},
		{`int v __attribute__((section("__DATA,__x,regular,bogus"))) = 1;`, notValid + "has invalid attribute", false},
		{`int v __attribute__((section("__DATA,__x,regular,no_dead_strip,4"))) = 1;`, notValid + "cannot have a stub size specified because it does not have type 'symbol_stubs'", false},
		{`int v __attribute__((section("__DATA,__x,symbol_stubs"))) = 1;`, notValid + "of type 'symbol_stubs' requires a size specifier", false},
		{`void f(void) __attribute__((section(".text.hot"))); void f(void) {}`, notValid + "requires a segment and section separated by a comma", false},
		{`int f(void) { return 1; } int g(void) __attribute__((alias("f")));`, "aliases are not supported on darwin", false},
		{`int v = 1; extern int w __attribute__((alias("v")));`, "aliases are not supported on darwin", false},
		// Sections that hold no bytes of the file, or that a linker fills.
		{`int v __attribute__((section("__DATA,__x,thread_local_regular"))) = 1;`, "gaston puts nothing of a program into __DATA,__x, a section of the type 'thread_local_regular'", true},
		{`int v __attribute__((section("__DATA,__thread_vars"))) = 1;`, "gaston puts nothing of a program into __DATA,__thread_vars, a section of the type 'thread_local_variables'", true},
		{`int v __attribute__((section("__DATA,__la_symbol_ptr"))) = 1;`, "gaston puts nothing of a program into __DATA,__la_symbol_ptr, a section of the type 'lazy_symbol_pointers'", true},
		// clang's words, which it has when it writes the file.
		{`int v __attribute__((section("__DATA,__x,zerofill"))) = 1;`, "virtual section '__x' cannot have non-zero initializers", true},
		{`int v __attribute__((section("__DATA,__bss"))) = 1;`, "virtual section '__bss' cannot have non-zero initializers", true},
		{`int v __attribute__((section("__DATA,__x"))) = 1; int w __attribute__((section("__DATA,__x,cstring_literals"))) = 2;`, "section __DATA,__x is of two types", true},
		// What gaston has for no system: clang takes both for macOS.
		{`static int r(void) { return 1; } int g(void) __attribute__((ifunc("r")));`, "attribute 'ifunc' is not supported", true},
		{`static int w(void) __attribute__((weakref("f"))); int g(void) { return w(); }`, "attribute 'weakref' is not supported", true},
	} {
		t.Run(tt.want[max(0, len(tt.want)-40):], func(t *testing.T) {
			dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
			r := runIn(t, dir, bin, macTarget, "-c", "a.c")
			if r.status != 1 || !strings.Contains(r.stderr, tt.want) {
				t.Errorf("%s\nstatus %d and %q, want an error with %q", tt.src, r.status, r.stderr, tt.want)
			}
			if fileExists(filepath.Join(dir, "a.o")) {
				t.Errorf("%s\na.o was written", tt.src)
			}
			if hasClang && strings.HasPrefix(tt.want, "virtual section") {
				out, err := exec.Command("clang", macTarget, "-c", "-o", filepath.Join(dir, "clang.o"), filepath.Join(dir, "a.c")).CombinedOutput()
				if err == nil || !strings.Contains(string(out), "error: "+tt.want) {
					t.Errorf("%s\nclang: %v, and it says %q; the test has %q for its words", tt.src, err, out, tt.want)
				}
			}
			if !hasClang || tt.gastonOnly {
				return
			}
			out, err := exec.Command("clang", macTarget, "-fsyntax-only", filepath.Join(dir, "a.c")).CombinedOutput()
			if err == nil || !strings.Contains(string(out), "error: "+tt.want) {
				t.Errorf("%s\nclang: %v, and it says %q; the test has %q for its words", tt.src, err, out, tt.want)
			}
		})
	}

	// For Linux nothing of this holds: a section has one name, and an alias
	// is a symbol.
	dir := tree(t, map[string]string{"a.c": "int v __attribute__((section(\".mine\"))) = 1;\nint f(void) { return 1; }\nint g(void) __attribute__((alias(\"f\")));\n"})
	if r := runIn(t, dir, bin, "-c", "a.c"); r.status != 0 || r.stderr != "" {
		t.Errorf("for Linux: status %d\n%s", r.status, r.stderr)
	}
}

// TestMacOSAttrSymbols: what the attributes and the options make of a symbol,
// beside clang.
func TestMacOSAttrSymbols(t *testing.T) {
	hasClang := llvmToolOrNone("clang") != ""
	for _, tt := range []struct {
		name, src, args string
		want            map[string]string
		differs         string // a symbol that clang has another way, said in the test
	}{
		{name: "weak references", src: `
#if !__has_attribute(weak_import) || !__has_attribute(availability)
#error "gaston takes both for macOS, and says so"
#endif
extern int said(void) __attribute__((weak_import));
extern int later(void) __attribute__((availability(macos, introduced=99.0)));
extern int at_once(void) __attribute__((availability(macos, introduced=10.4)));
extern int now(void) __attribute__((availability(macos, introduced=13.0)));
extern int next(void) __attribute__((availability(macosx, introduced=13_1, deprecated=14.0, message="gone")));
extern int elsewhere(void) __attribute__((availability(ios, introduced=99.0)));
extern int plain_weak(void) __attribute__((weak));
extern int later_var __attribute__((availability(macos, introduced=99.0)));
extern int one, two __attribute__((weak_import)), three;
int defined(void) __attribute__((weak_import));
int defined(void) { return 1; }
int f(void) {
	extern int in_block(void) __attribute__((weak_import));
	return (said ? said() : 0) + (later ? later() : 0) + at_once() + now() + (next ? next() : 0) + elsewhere() +
		(plain_weak ? plain_weak() : 0) + later_var + one + two + three + (in_block ? in_block() : 0);
}`,
			want: map[string]string{
				"_said": "(undefined) weak external", "_later": "(undefined) weak external", "_at_once": "(undefined) external",
				"_now": "(undefined) external", "_next": "(undefined) weak external", "_elsewhere": "(undefined) external",
				"_plain_weak": "(undefined) weak external", "_later_var": "(undefined) weak external", "_one": "(undefined) external",
				"_two": "(undefined) weak external", "_three": "(undefined) external", "_defined": "(__TEXT,__text) external",
				"_f": "(__TEXT,__text) external", "_in_block": "(undefined) weak external",
			}},
		{name: "a newer macOS", args: "-mmacos-version-min=14.0 --target=arm64-apple-macos", src: `
extern int next(void) __attribute__((availability(macos, introduced=13.1)));
extern int later(void) __attribute__((availability(macos, introduced=14.0.1)));
int f(void) { return next() + (later ? later() : 0); }`,
			want: map[string]string{"_next": "(undefined) external", "_later": "(undefined) weak external", "_f": "(__TEXT,__text) external"}},
		{name: "not of a symbol", src: `
struct s { int a __attribute__((availability(macos, introduced=99.0))); } __attribute__((availability(macos, introduced=99.0)));
enum e { A __attribute__((availability(macos, introduced=99.0))) = 1, B } __attribute__((availability(macos, introduced=99.0)));
typedef int late_t __attribute__((availability(macos, introduced=99.0)));
int callee(int p __attribute__((availability(macos, introduced=99.0))));
extern enum e2 { C __attribute__((availability(macos, introduced=99.0))) } var;
extern int (*pointer)(int p __attribute__((weak_import)));
int f(void) { late_t x = B; struct s s = {x}; int local __attribute__((weak_import)) = 2; return s.a + var + callee(local) + pointer(3); }`,
			want: map[string]string{"_callee": "(undefined) external", "_var": "(undefined) external", "_pointer": "(undefined) external",
				"_f": "(__TEXT,__text) external"}},
		{name: "behind the star of a declarator", src: `
static int target = 1;
extern int * __attribute__((availability(macos, introduced=99.0))) later;
int * __attribute__((retain)) kept = &target;
int of_a_parameter(int *p __attribute__((weak_import)));
extern int (*pointer)(int p __attribute__((weak_import)));
int f(void) { return *later + of_a_parameter(kept) + pointer(1); }`,
			want: map[string]string{
				"_target": "(__DATA,__data) non-external", "_later": "(undefined) weak external",
				"_kept": "(__DATA,__data) external [no dead strip]", "_of_a_parameter": "(undefined) external",
				"_pointer": "(undefined) external", "_f": "(__TEXT,__text) external",
			}},
		{name: "kept, of a function", src: `
int f(void) {
	static char id[] __attribute__((used, section("__DATA,__ids"))) = "abc";
	static int number __attribute__((retain)) = 2;
	static int plain = 3;
	return plain;
}`,
			want: map[string]string{
				"___static_f_id": "(__DATA,__ids) non-external [no dead strip]", "___static_f_number": "(__DATA,__data) non-external [no dead strip]",
				"___static_f_plain": "(__DATA,__data) non-external", "_f": "(__TEXT,__text) external",
			}},
		{name: "kept, and tentative", args: "-fcommon", src: "int tentative __attribute__((used));\n",
			want: map[string]string{"_tentative": "(common) external [no dead strip]"}},
		{name: "by hand, where the constructors are", src: `
static void by_hand(void) {}
__attribute__((used, section("__DATA,__mod_init_func"))) static void (*listed)(void) = by_hand;
__attribute__((constructor)) static void by_attribute(void) {}`,
			want: map[string]string{
				"_by_hand": "(__TEXT,__text) non-external", "_listed": "(__DATA,__mod_init_func) non-external [no dead strip]",
				"_by_attribute": "(__TEXT,__text) non-external",
			}},
		{name: "kept", src: `
__attribute__((used)) static int used_number = 5;
__attribute__((used)) static int used_function(void) { return 1; }
int kept_number __attribute__((retain)) = 6;
int kept_zero __attribute__((retain, used));
__attribute__((retain)) int kept_function(void) { return 2; }
int plain = 7;`,
			want: map[string]string{
				"_used_number": "(__DATA,__data) non-external [no dead strip]", "_used_function": "(__TEXT,__text) non-external [no dead strip]",
				"_kept_number": "(__DATA,__data) external [no dead strip]", "_kept_zero": "(__DATA,__bss) external [no dead strip]",
				"_kept_function": "(__TEXT,__text) external [no dead strip]", "_plain": "(__DATA,__data) external",
			},
			// clang has what a file defines without a value in a section of its
			// own, __DATA,__common, which a linker puts with __bss.
			differs: "_kept_zero"},
		{name: "for the program only", src: `
__attribute__((visibility("hidden"))) int hidden(void) { return 1; }
__attribute__((visibility("internal"))) int internal = 2;
__attribute__((visibility("hidden"))) extern int elsewhere;
#pragma GCC visibility push(hidden)
int pushed(void) { return elsewhere; }
int pushed_number = 3;
#pragma GCC visibility pop
__attribute__((weak, visibility("hidden"))) int weak_hidden(void) { return 4; }
int seen(void) { return 5; }`,
			want: map[string]string{
				"_hidden": "(__TEXT,__text) private external", "_internal": "(__DATA,__data) private external",
				"_elsewhere": "(undefined) external", "_pushed": "(__TEXT,__text) private external",
				"_pushed_number": "(__DATA,__data) private external", "_weak_hidden": "(__TEXT,__text) weak private external",
				"_seen": "(__TEXT,__text) external",
			}},
		{name: "-fvisibility=hidden", args: "-fvisibility=hidden", src: `
int a(void) { return 1; }
__attribute__((visibility("default"))) int b(void) { return 2; }
extern int c(void);
int d = 3;
int e(void) { return c(); }`,
			want: map[string]string{
				"_a": "(__TEXT,__text) private external", "_b": "(__TEXT,__text) external", "_c": "(undefined) external",
				"_d": "(__DATA,__data) private external", "_e": "(__TEXT,__text) private external",
			}},
		{name: "-fcommon", args: "-fcommon", src: "int tentative;\nstatic int own;\nint zero = 0;\nlong wide[4];\nint f(void) { return own; }\n",
			want: map[string]string{
				"_tentative": "(common) external", "_own": "(__DATA,__bss) non-external", "_zero": "(__DATA,__data) external",
				"_wide": "(common) external", "_f": "(__TEXT,__text) external",
			},
			// clang has a variable that is given the value zero in __DATA,__common
			// as well; gaston where the ones with a value are.
			differs: "_zero"},
		{name: "-fno-common", args: "-fno-common", src: "int tentative;\nstatic int own;\nint f(void) { return own; }\n",
			want:    map[string]string{"_tentative": "(__DATA,__bss) external", "_own": "(__DATA,__bss) non-external", "_f": "(__TEXT,__text) external"},
			differs: "_tentative"}, // __DATA,__common, as above
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
			args := strings.Fields(tt.args)
			f, _ := machoObject(t, dir, append(args, "a.c")...)
			got := attrSymbols(f)
			diffMaps(t, "symbol", got, tt.want)
			if !hasClang {
				return
			}
			if !strings.Contains(tt.args, "common") {
				args = append(args, "-fno-common") // as clang is run in all these tests: see abiClangMachO
			}
			clangs := attrSymbols(clangObject(t, dir, filepath.Join(dir, "a.c"), args...))
			if tt.differs != "" {
				if clangs[tt.differs] == got[tt.differs] {
					t.Errorf("clang has %s as gaston has it, %q, and the test says that it does not", tt.differs, got[tt.differs])
				}
				delete(clangs, tt.differs)
				delete(got, tt.differs)
			}
			diffMaps(t, "symbol (gaston's, clang's)", got, clangs)
		})
	}

	// The default is -fno-common, as clang's.
	dir := tree(t, map[string]string{"a.c": "int tentative;\n"})
	f, _ := machoObject(t, dir, "a.c")
	if got := attrSymbols(f)["_tentative"]; got != "(__DATA,__bss) external" {
		t.Errorf("without an option a tentative definition is %q, want a definition", got)
	}

	// A symbol that other files see and that the file is sure to get: Mach-O
	// has none, and clang says so.
	dir = tree(t, map[string]string{"a.c": "__attribute__((visibility(\"protected\"))) int f(void) { return 1; }\n"})
	r := runIn(t, dir, driverBin(t), macTarget, "-c", "a.c")
	const says = "target does not support 'protected' visibility; using 'default'"
	if r.status != 0 || !strings.Contains(r.stderr, "warning: "+says) {
		t.Errorf("protected: status %d and %q, want a warning: %s", r.status, r.stderr, says)
	}
	if hasClang {
		out, err := exec.Command("clang", macTarget, "-fsyntax-only", filepath.Join(dir, "a.c")).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "warning: "+says) {
			t.Errorf("clang: %v, and it says %q; the test has %q for its words", err, out, says)
		}
	}
}

// TestMacOSAttrNotElsewhere: what is for macOS only is as it was for Linux.
// weak_import is no attribute there, and neither it nor an availability makes
// a reference weak.
func TestMacOSAttrNotElsewhere(t *testing.T) {
	dir := tree(t, map[string]string{"a.c": `
extern int said(void) __attribute__((weak_import));
static int kept __attribute__((retain)) = 1;
int f(void) { return said() + kept; }
`})
	r := runIn(t, dir, driverBin(t), "-c", "a.c")
	if r.status != 0 || !strings.Contains(r.stderr, "'weak_import' attribute directive ignored") {
		t.Errorf("status %d and %q, want the warning that weak_import is ignored", r.status, r.stderr)
	}
	out, err := exec.Command("readelf", "-sW", filepath.Join(dir, "a.o")).CombinedOutput()
	if err != nil {
		t.Skipf("readelf: %v", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasSuffix(line, " said") && !strings.Contains(line, "GLOBAL") {
			t.Errorf("for Linux the reference is not an ordinary one: %s", line)
		}
	}
}

// TestMacOSAttrAfterDeclarator: an attribute between the declarator of a
// function and its body. GNU C has none there and gaston refuses it for
// Linux, as gcc does. clang has it, and the headers of macOS write the
// availability of an inline function so (CFUserNotification.h of
// CoreFoundation), so for macOS it is read; a definition in the old style
// has its declarations there, after such an attribute or without one.
func TestMacOSAttrAfterDeclarator(t *testing.T) {
	dir := tree(t, map[string]string{"a.c": `
static inline unsigned long shifted(long i) __attribute__((availability(macos,introduced=10.0))) __attribute__((availability(ios,unavailable))) {return 1UL << (8 + i);}
int plain(int x) __attribute__((unused)) { return x + 1; }
int old(a, b) int a; long b; { return a + (int)b; }
int marked(a) __attribute__((unused)) int a; { return a; }
unsigned long uses(void) { return shifted(2) + plain(1) + old(1, 2L) + marked(3); }
`})
	bin := driverBin(t)
	if r := runIn(t, dir, bin, macTarget, "-c", "a.c", "-o", "mac.o"); r.status != 0 || r.stderr != "" {
		t.Fatalf("for macOS: status %d\n%s", r.status, r.stderr)
	}
	f, err := macho.Open(filepath.Join(dir, "mac.o"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var names []string
	for _, s := range f.Symtab.Syms {
		if s.Sect != 0 && !ownLabel.MatchString(s.Name) {
			names = append(names, s.Name)
		}
	}
	slices.Sort(names)
	if want := []string{"_marked", "_old", "_plain", "_shifted", "_uses"}; !slices.Equal(names, want) {
		t.Errorf("the object file defines %v, want %v", names, want)
	}
	if r := runIn(t, dir, bin, "-c", "a.c", "-o", "linux.o"); r.status != 1 ||
		strings.Count(r.stderr, "attributes should be specified before the declarator in a function definition") != 3 {
		t.Errorf("for Linux: status %d and %q, want the three errors of gcc", r.status, r.stderr)
	}
	if _, err := exec.LookPath("clang"); err == nil {
		if err := clangRuns(macTarget, "-c", "-w", "-o", filepath.Join(dir, "clang.o"), filepath.Join(dir, "a.c")); err != nil {
			t.Errorf("clang does not take the file: %v", err)
		}
	}
}

// TestMacOSRunAttrs: the program on a Mac, in every pairing of gaston, clang
// -O0 and clang -O2, linked by the cc of the Mac and by gaston: it prints
// attr.want.
func TestMacOSRunAttrs(t *testing.T) {
	needMac(t)
	runPairings(t, macAttrSources, "testdata/mac/attr.want")
}

// TestMacOSRunMissing: a function and a variable that are missing where the
// program runs. The reference to each is weak, so the program starts, and
// finds a null address. The linker is told that it need not find them
// (-undefined dynamic_lookup).
func TestMacOSRunMissing(t *testing.T) {
	needMac(t)
	const want = "missing function: -1\nmissing variable: -1\nthere: 1\n"
	runEach(t, []abiCC{abiClangMachO("-O0"), abiGastonMachO(t), abiClangMachO("-O2")}, "testdata/mac/attr_missing.c", want,
		"-Wl,-undefined,dynamic_lookup")
}
