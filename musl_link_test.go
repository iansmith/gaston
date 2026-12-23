package main

import (
	"debug/elf"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tests of the linker with programs of several files, in musl mode. Each file
// is given as source text; util.h has the output functions.

// compileSources compiles each source to an object called <name>.o and
// returns the paths in order. Sources are name, text pairs.
func compileSources(t *testing.T, sources ...string) []string {
	t.Helper()
	dir := t.TempDir()
	var objs []string
	for i := 0; i < len(sources); i += 2 {
		src := filepath.Join(dir, sources[i]+".c")
		if err := os.WriteFile(src, []byte("#include \"util.h\"\n"+sources[i+1]), 0644); err != nil {
			t.Fatal(err)
		}
		obj := filepath.Join(dir, sources[i]+".o")
		opts := sweepOptions{includes: []string{muslArchOverlay, "testdata/musl_arch"}, strictAsm: true}
		if class := compileUnit(muslUnit{src: src}, opts, obj); class != "" {
			t.Fatalf("%s: %s", sources[i], class)
		}
		objs = append(objs, obj)
	}
	return objs
}

func archiveOf(t *testing.T, objs ...string) string {
	t.Helper()
	lib := filepath.Join(t.TempDir(), "libx.a")
	if err := archiveCreate(lib, objs); err != nil {
		t.Fatal(err)
	}
	return lib
}

// muslOutput links the inputs, runs the program and returns what it printed.
func muslOutput(t *testing.T, inputs ...string) string {
	t.Helper()
	requireProgRunner(t)
	out, err := progCmd(linkMuslArch(t, inputs...)).Output()
	if err != nil {
		t.Fatalf("run: %v, stdout:\n%s", err, out)
	}
	return string(out)
}

func wantLinkError(t *testing.T, want string, inputs ...string) {
	t.Helper()
	err := linkWithOptions(filepath.Join(t.TempDir(), "prog"), nil, inputs, linkOptions{musl: true})
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got error %v, want one with %q", err, want)
	}
}

const arrayWalker = `
typedef void (*fn)(void);
extern __attribute__((weak, visibility("hidden"))) fn __init_array_start[], __init_array_end[];
extern __attribute__((weak, visibility("hidden"))) fn __fini_array_start[], __fini_array_end[];
extern __attribute__((weak)) fn __preinit_array_start[], __preinit_array_end[];
void _start_c(long *sp)
{
	fn *p;
	for (p = __preinit_array_start; p != __preinit_array_end; p++) (*p)();
	for (p = __init_array_start; p != __init_array_end; p++) (*p)();
	put("main\n");
	for (p = __fini_array_end; p != __fini_array_start; ) { p--; (*p)(); }
	finish();
}`

// TestMuslLinkInitArray: the entries of every file are run, by priority and
// then in link order, by a loop like the one in musl's __libc_start_main.c.
func TestMuslLinkInitArray(t *testing.T) {
	const ctor = `
typedef void (*fn)(void);
#define RUN(id, sec, text) static void f##id(void) { put(text); } \
	static fn p##id __attribute__((section(sec), used)) = f##id;
`
	objs := compileSources(t, "main", arrayWalker,
		"a", ctor+`
RUN(1, ".init_array", "a plain\n")
RUN(2, ".init_array.1000", "a 1000\n")
RUN(3, ".fini_array", "a fini\n")`,
		"b", ctor+`
RUN(1, ".init_array", "b plain\n")
RUN(2, ".init_array.200", "b 200\n")
RUN(3, ".fini_array", "b fini\n")
RUN(4, ".preinit_array", "b pre\n")`)
	want := "b pre\nb 200\na 1000\na plain\nb plain\nmain\nb fini\na fini\n"
	if got := muslOutput(t, objs...); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := muslOutput(t, objs[0]); got != "main\n" {
		t.Errorf("without entries: got %q", got)
	}
	strong := compileSources(t, "main", `
extern char __init_array_start[];
extern char __init_array_end[];
void _start_c(long *sp) { check("empty", (long)__init_array_end, (long)__init_array_start); finish(); }`)
	if got := muslOutput(t, strong[0]); got != "empty ok\n" {
		t.Errorf("without entries, strong references: got %q", got)
	}
}

// TestMuslLinkSectionBounds: the pieces of a section are contiguous across
// files, and __start_ and __stop_ symbols mark its ends.
func TestMuslLinkSectionBounds(t *testing.T) {
	entry := `
struct entry { char *name; long *value; };
__attribute__((section("table"))) `
	got := muslOutput(t, compileSources(t, "main", entry+`struct entry first = { "first ", 0 };
extern struct entry __start_table[], __stop_table[];
extern __attribute__((weak)) char __start_absent[];
void _start_c(long *sp)
{
	long i;
	long n = ((long)__stop_table - (long)__start_table) / sizeof(struct entry);
	for (i = 0; i < n; i++) {
		put(__start_table[i].name);
		if (__start_table[i].value) check("value", *__start_table[i].value, 7);
	}
	check("no such section", (long)__start_absent, 0);
	finish();
}`,
		"a", "static long filler = 1, v = 7;"+entry+`struct entry a[2] = { { "a0 ", &v }, { "a1 ", 0 } };`,
		"b", entry+`struct entry b = { "b ", 0 };`)...)
	if want := "first a0 value ok\na1 b no such section ok\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	wantLinkError(t, "'__start_absent'", compileSources(t, "main",
		`extern char __start_absent[]; void _start_c(long *sp) { put(__start_absent); }`)...)
}

// TestMuslLinkAlignment: an object keeps its alignment whatever is linked
// before it.
func TestMuslLinkAlignment(t *testing.T) {
	src := func(id string) string {
		return strings.ReplaceAll(`
char pad@ = 1;
static char bpad@;
__attribute__((aligned(256))) long data@ = 1;
__attribute__((aligned(512))) static long bss@;
__attribute__((aligned(65536))) long common@;
__attribute__((section("own"))) long opad@ = 1;
__attribute__((section("own"), aligned(1024))) long own@ = 1;
void test@(void)
{
	check("data", (long)&data@ % 256 + pad@, 1);
	check("bss", (long)&bss@ % 512 + bpad@, 0);
	check("common", (long)&common@ % 65536, 0);
	check("section", (long)&own@ % 1024 + opad@, 1);
}`, "@", id)
	}
	got := muslOutput(t, compileSources(t, "main", `
long first = 1;
void test1(void);
void test2(void);
void _start_c(long *sp) { test1(); test2(); finish(); }`, "a", src("1"), "b", src("2"))...)
	if strings.Count(got, " ok\n") != 8 || strings.Contains(got, "FAIL") {
		t.Errorf("got:\n%s", got)
	}
}

// TestMuslLinkPrecedence: strong beats common beats weak, in either order.
// References from the file with the losing definition follow the winner.
func TestMuslLinkPrecedence(t *testing.T) {
	main := `
extern long s, c;
long own_s(void);
long own_c(void);
long hid(void);
extern __attribute__((weak, visibility("hidden"))) long absent;
void _start_c(long *sp)
{
	check("strong", s, 2);
	check("strong, seen by the weak file", own_s(), 2);
	check("common", c, 0);
	check("common, seen by the weak file", own_c(), 0);
	check("hidden", hid(), 5);
	check("hidden weak undefined", (long)&absent, 0);
	finish();
}`
	weak := `
__attribute__((weak)) long s = 1;
__attribute__((weak)) long c = 1;
extern __attribute__((visibility("hidden"))) long h;
long own_s(void) { return s; }
long own_c(void) { return c; }
long hid(void) { return h; }`
	strong := `long s = 2; long c; __attribute__((visibility("hidden"))) long h = 5;`
	objs := compileSources(t, "main", main, "weak", weak, "strong", strong)
	for _, order := range [][]string{objs, {objs[2], objs[1], objs[0]}, {objs[0], archiveOf(t, objs[1:]...)}} {
		if got := muslOutput(t, order...); strings.Count(got, " ok\n") != 6 {
			t.Errorf("got:\n%s", got)
		}
	}
}

// TestMuslLinkArchive: which members of an archive take part.
func TestMuslLinkArchive(t *testing.T) {
	objs := compileSources(t,
		// Like musl's exit.c: a hook that does nothing unless a file that
		// needs it is linked.
		"exit", `static void dummy(void) { put("no stdio\n"); }
extern __attribute__((weak, alias("dummy"))) void flush(void);
void leave(void) { flush(); finish(); }`,
		"stdio", `void flush(void) { put("flush\n"); } void print(char *s) { put(s); }`,
		"other", `void print(char *s) { put("wrong member\n"); } void other(void) { put("other\n"); }`)
	lib := archiveOf(t, objs...)
	link := func(body string) string {
		return muslOutput(t, compileSources(t, "main", `void leave(void);
void print(char *s);
__attribute__((weak)) void other(void);
void _start_c(long *sp) { `+body+` }`)[0], lib)
	}
	if got := link(`leave();`); got != "no stdio\n" {
		t.Errorf("weak default: got %q", got)
	}
	if got := link(`print("hi\n"); leave();`); got != "hi\nflush\n" {
		t.Errorf("strong override: got %q", got)
	}
	if got := link(`other(); if (other) put("pulled\n"); leave();`); got != "no stdio\n" {
		t.Errorf("weak reference: got %q", got)
	}
}

// TestMuslLinkArchiveOnce: a member that defines two wanted symbols is not
// joined by another member that defines one of them; if both are needed for
// other reasons, the clash is an error.
func TestMuslLinkArchiveOnce(t *testing.T) {
	lib := archiveOf(t, compileSources(t,
		"clash", `void y(void) { put("clash y\n"); } void z(void) {}`,
		"both", `void x(void) { put("x\n"); } void y(void) { put("both y\n"); }`)...)
	first := compileSources(t, "main", `void x(void); void y(void); void _start_c(long *sp) { x(); y(); finish(); }`)
	if got := muslOutput(t, first[0], lib); got != "x\nboth y\n" {
		t.Errorf("got %q", got)
	}
	second := compileSources(t, "main", `void x(void); void z(void); void _start_c(long *sp) { x(); z(); finish(); }`)
	wantLinkError(t, "duplicate definition of 'y'", second[0], lib)
}

// TestMuslLinkBadInput: input the linker does not understand is an error.
func TestMuslLinkBadInput(t *testing.T) {
	obj := compileSources(t, "main", `
long table[2] = { 1, 2 };
__attribute__((section("own"))) long *p = &table[1];
void _start_c(long *sp) { finish(); }`)[0]
	good, err := os.ReadFile(obj)
	if err != nil {
		t.Fatal(err)
	}
	f, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	own := -1
	for i, s := range f.Sections {
		if s.Name == "own" {
			own = i
		}
	}
	shoff := int(binary.LittleEndian.Uint64(good[40:]))
	edit := func(section int, field int, value byte) string {
		raw := append([]byte(nil), good...)
		raw[shoff+section*64+field] = value
		path := filepath.Join(t.TempDir(), "edited.o")
		if err := os.WriteFile(path, raw, 0644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	const shType, shFlagsHigh, shInfo = 4, 9, 44
	wantLinkError(t, "'p' is thread-local in one file and not in another", edit(own, shFlagsHigh, byte(elf.SHF_TLS>>8)))
	wantLinkError(t, "section own of type", edit(own, shType, byte(elf.SHT_HASH)))
	wantLinkError(t, "relocation section .relaown", edit(own+1, shInfo, objSecRodata))

	junk := filepath.Join(t.TempDir(), "junk.o")
	if err := os.WriteFile(junk, []byte("not an object"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := archiveCreate(filepath.Join(t.TempDir(), "libx.a"), []string{obj, junk}); err == nil {
		t.Error("archiveCreate accepted a file that is not an object")
	}
	lib := archiveOf(t, obj)
	raw, err := os.ReadFile(lib)
	if err != nil {
		t.Fatal(err)
	}
	raw[strings.Index(string(raw), elf.ELFMAG)] = 0
	if err := os.WriteFile(lib, raw, 0644); err != nil {
		t.Fatal(err)
	}
	wantLinkError(t, "main.o", lib)
}

// TestCustomSectionSymbols: static functions and variables in a section of
// their own are local, and a section cannot hold both code and data.
func TestCustomSectionSymbols(t *testing.T) {
	src := `__attribute__((section("own"))) static long v = @;
__attribute__((section(".text.own"))) static long f(void) { return v; }
long get@(void) { return f(); }`
	objs := compileSources(t, "a", strings.ReplaceAll(src, "@", "1"), "b", strings.ReplaceAll(src, "@", "2"),
		"main", `long get1(void); long get2(void);
void _start_c(long *sp) { check("a", get1(), 1); check("b", get2(), 2); finish(); }`)
	if got := muslOutput(t, objs...); got != "a ok\nb ok\n" {
		t.Errorf("got %q", got)
	}
	f, err := elf.Open(objs[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	firstGlobal := int(f.Section(".symtab").Info) - 1 // Symbols omits entry 0
	for i, s := range syms {
		if local := elf.ST_BIND(s.Info) == elf.STB_LOCAL; local != (i < firstGlobal) {
			t.Errorf("symbol %d (%s): local %v, first global is %d", i, s.Name, local, firstGlobal)
		}
	}

	src2 := filepath.Join(t.TempDir(), "mixed.c")
	if err := os.WriteFile(src2, []byte(`__attribute__((section(".text.m"))) long v = 1;
__attribute__((section(".text.m"))) long f(void) { return 1; }`), 0644); err != nil {
		t.Fatal(err)
	}
	if class := compileUnit(muslUnit{src: src2}, sweepOptions{}, filepath.Join(t.TempDir(), "mixed.o")); class == "" {
		t.Error("a variable in a section with functions compiled")
	}
}
