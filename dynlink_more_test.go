package main

import (
	"debug/elf"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// write puts a file into the directory of the test.
func (b *dynBench) write(name, text string) {
	b.Helper()
	if err := os.WriteFile(filepath.Join(b.dir, name), []byte(text), 0o666); err != nil {
		b.Fatal(err)
	}
}

// run runs the program and wants an output.
func (b *dynBench) run(what, want string) {
	b.Helper()
	if got := runIn(b.T, b.dir, filepath.Join(b.dir, "prog")); got.stdout != want || got.status != 0 {
		b.Errorf("%s: status %d, printed %q, want %q %s", what, got.status, got.stdout, want, got.stderr)
	}
}

// program links prog of an object with the start-up code.
func (b *dynBench) program(kind string, inputs ...string) {
	b.Helper()
	start := b.object(b.gaston, "start", "", "-fPIE")
	b.link(b.gaston, b.executable(kind, append(inputs, start)...)...)
}

const useVersions = `
int printf(const char *, ...); int fflush(void *);
int one(void), two(void), pattern_a(void);
int main(void) { printf("%d %d %d\n", one(), two(), pattern_a()); fflush(0); return 0; }
`

// TestDynamicVersions: a version script says what a library shows, and under
// which versions; the program asks for these, and the loader checks them.
func TestDynamicVersions(t *testing.T) {
	b := newDynBench(t)
	lib := b.object(b.gaston, "versions", `
int one(void) { return 1; } int two(void) { return 2; } int pattern_a(void) { return 3; } int pattern_b(void) { return 4; }
int secret(void) { return 5; } int other(void) { return secret(); }`, "-fPIC")
	b.write("v.map", `
/* A comment. */
V_1.0 { global: one; f; "pattern_a"; patter[m-o]_*; "one_*"; extern "C" { nothing; }; local: *; };
V_1.1 { global: two; f; } V_1.0;  # another
`)
	b.link(b.gaston, "-shared", "-o", "lib.so", lib, "-Wl,--version-script=v.map", "-Wl,-soname,lib.so")
	names := func(file string) (out []string) {
		f, err := elf.Open(filepath.Join(b.dir, file))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		syms, err := f.DynamicSymbols()
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range syms {
			if s.Section != elf.SHN_UNDEF && s.Section != elf.SHN_ABS {
				out = append(out, s.Name)
			}
		}
		slices.Sort(out)
		return out
	}
	if got := strings.Join(names("lib.so"), " "); got != "one pattern_a pattern_b two" {
		t.Errorf("the library shows %s", got)
	}
	prog := b.object(b.gaston, "useversions", useVersions, "-fPIE")
	for _, kind := range []string{"-pie", "-no-pie"} {
		b.program(kind, prog, "lib.so")
		b.run("versions "+kind, "1 2 3\n")
	}
	if b.gcc {
		out := b.must("readelf", "-W", "-V", "lib.so") + b.must("readelf", "-W", "-V", "prog")
		for _, want := range []string{"Flags: BASE  Index: 1  Cnt: 1  Name: lib.so", "Index: 2  Cnt: 1  Name: V_1.0", "Index: 3  Cnt: 2  Name: V_1.1",
			"Parent 1: V_1.0", "File: lib.so  Cnt: 2", "Name: V_1.0", "Name: V_1.1"} {
			if !strings.Contains(out, want) {
				t.Errorf("readelf does not show %q in\n%s", want, out)
			}
		}
		b.sameAsLd("version script", nil, "-shared", lib, "-Wl,--version-script=v.map", "-Wl,-soname,lib.so")
		// Two versions of one function, by the names that assembly gives them.
		both := b.object("gcc", "symver", `
int old_f(void) { return 1; } int new_f(void) { return 2; }
__asm__(".symver old_f,f@V_1.0"); __asm__(".symver new_f,f@@V_1.1");`, "-fPIC")
		b.link(b.gaston, "-shared", "-o", "libf.so", both, "-Wl,--version-script=v.map", "-Wl,-soname,libf.so")
		b.sameAsLd("symver", nil, "-shared", both, "-Wl,--version-script=v.map", "-Wl,-soname,libf.so")
		use := b.object("gcc", "usef", `
int printf(const char *, ...); int fflush(void *); int f(void), oldf(void); __asm__(".symver oldf,f@V_1.0");
int main(void) { printf("%d %d\n", f(), oldf()); fflush(0); return 0; }`, "-fPIE")
		b.program("-pie", use, "libf.so")
		b.run("two versions", "2 1\n")
	}
	// A list without a name only hides.
	b.write("anon.map", "{ global: one; local: *; };")
	b.link(b.gaston, "-shared", "-o", "anon.so", lib, "-Wl,--version-script,anon.map")
	if got := strings.Join(names("anon.so"), " "); got != "one" {
		t.Errorf("with a list without a name the library shows %s", got)
	}
	b.write("bad.map", "V { global one; }")
	for _, bad := range []string{"bad.map", "none.map"} {
		b.linkError(bad, "-shared", "-o", "x.so", lib, "-Wl,--version-script="+bad)
	}
}

// TestDynamicHash: either table finds the symbols, those of a library with many
// too, and the loader may bind a function when it is called first.
func TestDynamicHash(t *testing.T) {
	b := newDynBench(t)
	var lib, prog strings.Builder
	prog.WriteString("int printf(const char *, ...); int fflush(void *);\n")
	const n = 400
	for i := range n {
		name := "f" + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + "_" + strings.Repeat("z", i/26)
		lib.WriteString("int " + name + "(void) { return 1; }\n")
		prog.WriteString("int " + name + "(void);\n")
	}
	prog.WriteString("int main(void) { int n = 0;\n")
	for _, l := range strings.Split(lib.String(), "\n") {
		if f := strings.Fields(l); len(f) > 1 {
			prog.WriteString("n += " + strings.TrimSuffix(f[1], "(void)") + "();\n")
		}
	}
	prog.WriteString("printf(\"%d\\n\", n); fflush(0); return 0; }\n")
	obj, use := b.object(b.gaston, "many", lib.String(), "-fPIC"), b.object(b.gaston, "usemany", prog.String(), "-fPIE")
	for _, style := range []string{"sysv", "gnu", "both"} {
		for _, z := range []string{"now", "lazy"} {
			b.link(b.gaston, "-shared", "-o", "lib.so", obj, "-Wl,-soname,lib.so", "-Wl,--hash-style="+style)
			b.program("-pie", use, "lib.so", "-Wl,-z,"+z, "-Wl,--hash-style="+style)
			b.run(style+" "+z, "400\n")
		}
	}
	b.linkError("hash style", "-shared", "-o", "x.so", obj, "-Wl,--hash-style=round")
}

// TestDynamicErrors: code that cannot be in the output, and symbols that are
// not there.
func TestDynamicErrors(t *testing.T) {
	b := newDynBench(t)
	src := `extern int x; int y; static int z; __thread int tl; int *p(void) { return &y; } int g(void);
int f(void) { return x + z + g(); } int t(void) { return tl; }`
	static, pic := b.object(b.gaston, "code", src, "-fno-pie"), b.object(b.gaston, "code", src, "-fPIC")
	pie := b.object(b.gaston, "code", src, "-fPIE")
	b.linkError("relocation R_AARCH64_ADR_PREL_PG_HI21 against symbol 'y' which may bind externally can not be used when making a shared object; recompile with -fPIC",
		"-shared", "-o", "x.so", static)
	b.linkError("recompile with -fPIC", "-shared", "-o", "x.so", pie)
	b.link(b.gaston, "-shared", "-o", "x.so", pic)
	for _, defs := range []string{"-Wl,-z,defs", "-Wl,--no-undefined"} {
		b.linkError("'g' (referenced by "+pic+")\n  'x' (referenced by "+pic+")", "-shared", "-o", "x.so", pic, defs)
	}
	start := b.object(b.gaston, "start", "", "-fPIE")
	main := b.object(b.gaston, "main", "int f(void); int main(void) { return f(); }", "-fPIE")
	b.linkError("'g' (referenced by ./x.so)", b.executable("-pie", main, start, "./x.so")...)
	b.linkError("'f' (referenced by "+main+")", b.executable("-pie", main, start)...)
	hidden := b.object(b.gaston, "hid", `__attribute__((visibility("hidden"))) int nowhere(void); int h(void) { return nowhere(); }`, "-fPIC")
	b.linkError("'nowhere'", "-shared", "-o", "y.so", hidden)
	b.linkError("duplicate definition of 'p' (in ", "-shared", "-o", "y.so", pic, pie)
	b.linkError("a shared library in a static link", "-static", "-o", "prog", main, start, "./x.so")
	// What a library needs has to be named if the program uses it too.
	b.link(b.gaston, "-shared", "-o", "libbase.so", b.object(b.gaston, "base", "int f(void) { return 0; }", "-fPIC"), "-Wl,-soname,libbase.so")
	b.link(b.gaston, "-shared", "-o", "libtop.so", b.object(b.gaston, "top", "int f(void); int top(void) { return f(); }", "-fPIC"), "-L.", "-lbase", "-Wl,-soname,libtop.so")
	b.linkError("name it on the command line", b.executable("-pie", main, start, "-L.", "-ltop")...)
	b.program("-pie", main, "-L.", "-ltop", "-lbase")
	b.run("both named", "")
}

// TestDynamicInputs: the order of the inputs and the options about those that
// follow them.
func TestDynamicInputs(t *testing.T) {
	b := newDynBench(t)
	who := func(name string) string {
		return b.object(b.gaston, "who"+name, "int who(void) { return "+name+"; } int unused"+name+"(void) { return 0; }", "-fPIC")
	}
	b.link(b.gaston, "-shared", "-o", "libone.so", who("1"), "-Wl,-soname,libone.so")
	b.link(b.gaston, "-shared", "-o", "libtwo.so", who("2"), "-Wl,-soname,libtwo.so")
	b.must(b.gaston, "-ar", "-o", "libthree.a", who("3"))
	b.must(b.gaston, "-ar", "-o", "libone.a", who("4"))
	b.write("libscript.so", "/* GNU ld script */\nGROUP ( ./libtwo.so AS_NEEDED ( libone.so ) )\n")
	main := b.object(b.gaston, "main", `int printf(const char *, ...); int fflush(void *);
int who(void); int main(void) { printf("%d\n", who()); fflush(0); return 0; }`, "-fPIE")
	needed := func() string {
		f, err := elf.Open(filepath.Join(b.dir, "prog"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		libs, _ := f.DynString(elf.DT_NEEDED)
		return strings.Join(slices.DeleteFunc(libs, func(l string) bool { return l == "libc.so.6" }), " ")
	}
	for _, tt := range []struct{ inputs, want, needed string }{
		{"-lone -ltwo", "1\n", "libone.so libtwo.so"},
		{"-ltwo -lone", "2\n", "libtwo.so libone.so"},
		{"-Wl,--as-needed -ltwo -lone", "2\n", "libtwo.so"},
		{"-Wl,--as-needed -ltwo -Wl,--no-as-needed -lone", "2\n", "libtwo.so libone.so"},
		{"-Wl,--push-state,--as-needed -ltwo -Wl,--pop-state -lone", "2\n", "libtwo.so libone.so"},
		{"-lthree -lone", "3\n", "libone.so"},
		{"-lone -lthree", "1\n", "libone.so"},
		{"-lone -Wl,--whole-archive -lthree -Wl,--no-whole-archive", "3\n", "libone.so"},
		{"-Wl,-Bstatic -lone -Wl,-Bdynamic -ltwo", "4\n", "libtwo.so"},
		{"-l:libone.a -ltwo", "4\n", "libtwo.so"},
		{"-lscript", "2\n", "libtwo.so"},
	} {
		b.program("-pie", append([]string{main, "-L."}, strings.Fields(tt.inputs)...)...)
		b.run(tt.inputs, tt.want)
		if got := needed(); got != tt.needed {
			t.Errorf("%s: needed are %s, want %s", tt.inputs, got, tt.needed)
		}
	}
}

// TestDynamicAtomics: the routines of the linker are a library's own, and it
// finds out about the processor itself.
func TestDynamicAtomics(t *testing.T) {
	b := newDynBench(t)
	lib := b.object(b.gaston, "atomics", `
extern char __aarch64_have_lse_atomics __attribute__((visibility("hidden")));
int counter; int add(int n) { return __atomic_fetch_add(&counter, n, __ATOMIC_SEQ_CST); }
int flag(void) { return __aarch64_have_lse_atomics; }
int wide(unsigned __int128 a, unsigned __int128 b) { return (int)(a / b); }`, "-fPIC")
	b.link(b.gaston, "-shared", "-o", "lib.so", lib, "-Wl,-soname,lib.so", b.libc)
	main := b.object(b.gaston, "main", `int printf(const char *, ...); int fflush(void *);
int add(int), flag(void); unsigned long getauxval(unsigned long); int counter; int mine;
int main(void) { add(3); __atomic_fetch_add(&mine, 2, __ATOMIC_SEQ_CST); printf("%d %d %d %d\n", add(1), counter, mine, flag() == (int)(getauxval(16) >> 8 & 1)); fflush(0); return 0; }`, "-fPIE")
	b.program("-pie", main, "lib.so")
	b.run("atomics", "3 4 2 1\n")
	f, err := elf.Open(filepath.Join(b.dir, "lib.so"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, _ := f.DynamicSymbols()
	for _, s := range syms {
		if s.Section != elf.SHN_UNDEF && (strings.HasPrefix(s.Name, "__aarch64") || strings.HasPrefix(s.Name, "__gaston")) {
			t.Errorf("the library shows %s", s.Name)
		}
	}
	// Without a C library there is nobody to ask, and the flag stays 0.
	b.link(b.gaston, "-shared", "-o", "alone.so", lib, "-Wl,-z,lazy")
}

// TestDynamicUnwind: the table of .eh_frame_hdr finds each function of gcc's
// objects.
func TestDynamicUnwind(t *testing.T) {
	b := newDynBench(t)
	if !b.gcc {
		t.Skip("no gcc")
	}
	src := `int g(int); int a(int x) { return g(x) + 1; } int b(int x) { return a(x) * 2; } static int c(int x) { return b(x) - a(x); } int d(int x) { return c(x) + c(x + 1); }`
	one, two := b.object("gcc", "unwind", src, "-fPIC", "-fexceptions"), b.object("gcc", "unwind2", "int h(int x) { return x; } int i(int x) { return h(x); }", "-fPIC", "-O2")
	count := map[string]int{}
	for _, linker := range []string{b.gaston, "gcc"} {
		b.link(linker, "-shared", "-o", "lib.so", one, two)
		f, err := elf.Open(filepath.Join(b.dir, "lib.so"))
		if err != nil {
			t.Fatal(err)
		}
		sec, eh := f.Section(".eh_frame_hdr"), f.Section(".eh_frame")
		if sec == nil || eh == nil {
			t.Fatalf("%s: no .eh_frame_hdr", linker)
		}
		data, _ := sec.Data()
		frames, _ := eh.Data()
		word := func(at int) uint64 { return uint64(int64(int32(binary.LittleEndian.Uint32(data[at:])))) }
		if string(data[:4]) != "\x01\x1b\x03\x3b" || sec.Addr+4+word(4) != eh.Addr {
			t.Errorf("%s: the header is % x", linker, data[:8])
		}
		starts := map[uint64]bool{}
		for i := range int(word(8)) {
			pc, fde := sec.Addr+word(12+8*i), sec.Addr+word(16+8*i)
			at := fde + 8 - eh.Addr
			if fde+8+uint64(int64(int32(binary.LittleEndian.Uint32(frames[at:])))) != pc {
				t.Errorf("%s: entry %d leads to another function", linker, i)
			}
			starts[pc] = true
		}
		syms, _ := f.DynamicSymbols()
		for _, s := range syms {
			if s.Section != elf.SHN_UNDEF && !starts[s.Value] {
				t.Errorf("%s: no entry for %s", linker, s.Name)
			}
		}
		count[linker] = len(starts)
		f.Close()
	}
	if count[b.gaston] != count["gcc"] {
		t.Errorf("entries: %v", count)
	}
}

// TestInputsOfAnyName: a file whose name does not say what it is goes to the
// linker, which looks into it, as with gcc: musl's Makefile and libtool call
// objects of shared libraries .lo and .lai.
func TestInputsOfAnyName(t *testing.T) {
	b := newDynBench(t)
	b.write("f.c", "int f(void) { return 40; }\n")
	b.write("g.c", "int g(void) { return 2; }\n")
	b.write("main.c", "extern int f(void), g(void);\nint main(void) { return f() + g(); }\n")
	bin := driverBin(t)
	b.must(bin, "-c", "-fPIC", "-o", "f.lo", "f.c")
	b.must(bin, "-c", "-o", "g.o", "g.c")
	b.must(bin, "-ar", "-o", "libg.archive", "g.o")
	b.must(bin, "-c", "-o", "main.obj", "main.c")
	b.must(bin, "--sysroot="+runtimeRoot(t), "-o", "static", "main.obj", "f.lo", "libg.archive")
	b.must("sh", "-c", "./static; test $? = 42")
	b.link(bin, "-shared", "-o", "libf.so.1", "f.lo")
	if typ := elfFileType(filepath.Join(b.dir, "libf.so.1")); typ != elf.ET_DYN {
		t.Errorf("libf.so.1 is of type %v", typ)
	}
}

// TestDynamicErratum: the code of a library is repaired as that of a program
// is (erratum.go), wherever the loader puts it.
func TestDynamicErratum(t *testing.T) {
	b := newDynBench(t)
	if !b.gcc {
		t.Skip("no gcc")
	}
	_, sites := erratumObjects(t)
	text, err := os.ReadFile("testdata/erratum/main.c")
	if err != nil {
		t.Fatal(err)
	}
	main := b.object(b.gaston, "main", string(text), "-fPIE")
	for _, tt := range []struct {
		name, flag string
		left       int // as in TestErratum843419
	}{{"full", "-Wl,--fix-cortex-a53-843419", 1}, {"off", "-mno-fix-cortex-a53-843419", 13}} {
		want, err := os.ReadFile("testdata/erratum/" + tt.name + ".want")
		if err != nil {
			t.Fatal(err)
		}
		b.link(b.gaston, "-shared", tt.flag, "-Wl,-Bsymbolic", "-o", "lib.so", sites, b.libc)
		code, base := codeOf(t, filepath.Join(b.dir, "lib.so"))
		if n := len(erratumSites(code, base, nil)); n != tt.left {
			t.Errorf("%s: %d sequences in the library, want %d", tt.name, n, tt.left)
		}
		b.program("-pie", main, "lib.so")
		b.run(tt.name, string(want))
	}
}

// TestDynamicAsked: what makes a program dynamic that uses no shared library.
func TestDynamicAsked(t *testing.T) {
	object := filepath.Join(t.TempDir(), "main.o")
	if err := os.WriteFile(object, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for args, want := range map[string]bool{
		"@": false, "-no-pie @": false, "-rdynamic @": false, "-pie @": true, "-Wl,-dynamic-linker,/ld.so @": true,
		"-Wl,-Bdynamic @": true, "-Wl,-Bdynamic -no-pie @": true, "-Wl,-Bstatic -Wl,-Bdynamic @": true,
		// It is about the inputs behind it.
		"@ -Wl,-Bdynamic": false, "-Wl,-Bdynamic -Wl,-Bstatic @": false, "-static -Wl,-Bdynamic @": false,
	} {
		o, err := parseArgs(append([]string{"-musl"}, strings.Fields(strings.ReplaceAll(args, "@", object))...))
		if err != nil {
			t.Fatalf("%s: %v", args, err)
		}
		if err := o.planLink(&muslAdditions{}, false, false); err != nil {
			t.Fatalf("%s: %v", args, err)
		}
		if got := o.plan != nil && o.plan.dyn != nil; got != want {
			t.Errorf("%s: dynamic is %v, want %v", args, got, want)
		}
	}
}
