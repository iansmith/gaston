package main

import (
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"gaston/internal/muslsrc"
)

// runOutput runs a program and returns what it printed.
func runOutput(t *testing.T, bin string) string {
	t.Helper()
	out, err := progCmd(bin).Output()
	if err != nil {
		t.Fatalf("run %s: %v, stdout:\n%s", filepath.Base(bin), err, out)
	}
	return string(out)
}

// TestTLSGccLink compiles the programs of testdata/tls with gaston, links them
// with the host's linker and C library, and compares their output with that of
// the same sources compiled by gcc. Files of the two compilers also mix.
func TestTLSGccLink(t *testing.T) {
	requireInterop(t)
	dir := t.TempDir()
	compile := func(cc, name string) string {
		src, obj := "testdata/tls/"+name+".c", filepath.Join(dir, name+"-"+cc+".o")
		if cc == "gaston" {
			if err := compileObjPath(src, obj, nil); err != nil {
				t.Fatal(err)
			}
		} else if out, err := exec.Command("gcc", "-w", "-O2", "-fno-pie", "-c", "-o", obj, src).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
		return obj
	}
	run := func(objs ...string) string {
		bin := strings.TrimSuffix(objs[0], ".o") + ".bin"
		args := append([]string{"-static", "-pthread", "-Wl,--fatal-warnings", "-o", bin}, objs...)
		if out, err := exec.Command("gcc", args...).CombinedOutput(); err != nil {
			t.Fatalf("gcc link: %v\n%s", err, out)
		}
		return runOutput(t, bin)
	}
	for _, files := range [][]string{{"objects"}, {"align"}, {"single"}, {"extern_main", "extern_defs"}, {"weak_main", "weak_defs"}} {
		var ref []string
		for _, f := range files {
			ref = append(ref, compile("gcc", f))
		}
		want := run(ref...)
		mixes := [][]string{{"gaston"}}
		if len(files) == 2 {
			mixes = [][]string{{"gaston", "gaston"}, {"gaston", "gcc"}, {"gcc", "gaston"}}
		}
		for _, ccs := range mixes {
			var objs []string
			for i, f := range files {
				objs = append(objs, compile(ccs[i], f))
			}
			if got := run(objs...); got != want {
				t.Errorf("%v by %v: got\n%swant\n%s", files, ccs, got, want)
			}
		}
	}
}

// TestTLSSpecifier: where __thread and _Thread_local may stand.
func TestTLSSpecifier(t *testing.T) {
	for _, tt := range []struct{ src, err string }{
		{"__thread int a;", ""},
		{"_Thread_local int a = 1;", ""},
		{"static __thread int a;", ""},
		{"_Thread_local static int a;", ""},
		{"int _Thread_local a;", ""},
		{"static _Alignas(64) __thread int a;", ""},
		{"__thread int (*f)(void), *(*g[2])(int);", ""},
		{"extern __thread int a; __thread int a = 2;", ""},
		{"struct s { int m; }; __thread struct s a, *b;", ""},
		{"struct s { int m; }; struct s __thread a;", ""},
		{"void f(void) { static __thread int a; extern __thread int b; a = b; }", ""},
		{"int a; void f(void) { static __thread int a; a = 1; }", ""},
		{"__thread int v; __thread long *a = 0; long g; __thread long *p = &g;", ""},

		{"void f(void) { __thread int a; }", "'__thread' on automatic variable 'a'"},
		{"void f(void) { if (1) { _Thread_local int a = 1; } }", "'_Thread_local' on automatic variable 'a'"},
		{"void f(__thread int a) {}", "'__thread' on a parameter"},
		{"void f(int a, _Thread_local int b);", "'_Thread_local' on a parameter"},
		{"__thread int f(void);", "'__thread' on function 'f'"},
		{"static __thread int f(void) { return 1; }", "'__thread' on function 'f'"},
		{"void f(void) { extern __thread int g(void); }", "'__thread' on function 'g'"},
		{"struct s { __thread int a; };", "'__thread' on a struct or union member"},
		{"struct s { int b; struct { _Thread_local int a; } c; };", "'_Thread_local' on a struct or union member"},
		{"typedef __thread int T;", "'__thread' on something other than a variable"},
		{"void f(void) { typedef __thread int T; }", "'__thread' on something other than a variable"},
		{"int a __thread;", "'__thread' after the declared name"},
		{"int a, __thread b;", "'__thread' after the declared name"},
		{"extern int a; __thread int a;", "'a' is declared both thread-local and not"},
		{"__thread int a; void f(void) { extern int a; a = 1; }", "'a' is declared both thread-local and not"},
		{"__thread int a; int *p = &a;", "the address of thread-local 'a' is not a constant"},
		{"__thread int a[4]; __thread int *p = &a[1];", "the address of thread-local 'a' is not a constant"},
		{"__thread int a[4]; int *p = a;", "the address of thread-local 'a' is not a constant"},
		{"void f(void) { static __thread int a; static int *p = &a; *p = 1; }", "is not a constant"},
		{`__thread int a __attribute__((section("own")));`, `thread-local 'a' cannot be placed in section "own"`},
	} {
		got := compileError(t, tt.src)
		if (tt.err == "") != (got == "") || !strings.Contains(got, tt.err) {
			t.Errorf("%s\n\tgot %q, want %q", tt.src, got, tt.err)
		}
	}
}

// compileError returns the first error of compiling src, "" if there is none.
func compileError(t *testing.T, src string) string {
	t.Helper()
	lex := newLexer(src, "test.c")
	yyParse(lex)
	if lex.errors > 0 {
		return lex.firstError
	}
	if err := semCheck(lex.result, false); err != nil {
		return err.Error()
	}
	if _, err := genObjectBytes(genIR(lex.result)); err != nil {
		return err.Error()
	}
	return ""
}

// TestTLSPicolibc: programs linked with picolibc have one thread, whose
// storage _start sets up.
func TestTLSPicolibc(t *testing.T) {
	requireInterop(t)
	lib := buildLibgastonc(t)
	for _, files := range [][]string{{"single"}, {"weak_main", "weak_defs"}} {
		dir := t.TempDir()
		ref := filepath.Join(dir, "ref")
		args := []string{"-w", "-o", ref}
		var objs []string
		for _, f := range files {
			src, obj := "testdata/tls/"+f+".c", filepath.Join(dir, f+".o")
			if err := compileObjPath(src, obj, nil); err != nil {
				t.Fatal(err)
			}
			args, objs = append(args, src), append(objs, obj)
		}
		if out, err := exec.Command("gcc", args...).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
		want := runOutput(t, ref)
		check := func(by string) {
			bin := filepath.Join(dir, "prog")
			if err := link(bin, append(objs[:len(objs):len(objs)], lib)); err != nil {
				t.Fatal(err)
			}
			if got := runOutput(t, bin); got != want {
				t.Errorf("%v by %s: got\n%swant\n%s", files, by, got, want)
			}
		}
		check("gaston")
		if len(files) == 2 {
			// The same second file from gcc.
			args := []string{"-O2", "-fno-pie", "-fno-section-anchors", "-c", "-o", objs[1], "testdata/tls/" + files[1] + ".c"}
			if out, err := exec.Command("gcc", args...).CombinedOutput(); err != nil {
				t.Fatalf("gcc: %v\n%s", err, out)
			}
			check("gaston and gcc")
		}
	}
}

// tlsVar is a variable of a TestTLSSegment program.
type tlsVar struct {
	align uint64
	init  int64 // 0: in .tbss
}

// TestTLSSegment checks PT_TLS and the offsets the linker puts into the code
// against the layout in musl's static_init_tls (src/env/__init_tls.c), and
// then lets musl's own copy of that function set the storage up.
func TestTLSSegment(t *testing.T) {
	for _, tt := range []struct {
		name       string
		vars       []tlsVar
		misaligned bool // the segment's address is not a multiple of its alignment
	}{
		{"plain", []tlsVar{{8, 1}, {8, 2}, {8, 0}}, false},
		{"zero_only", []tlsVar{{8, 0}, {64, 0}, {8, 0}}, false},
		{"init_only", []tlsVar{{8, 5}, {32, 6}}, false},
		{"tcb_padding", []tlsVar{{64, 7}, {8, 8}, {8, 0}}, false},
		{"misaligned", []tlsVar{{8, 1}, {8, 2}, {8, 3}, {64, 0}, {8, 0}}, true},
		{"second_page", []tlsVar{{8, 1}, {4096, 0}, {2048, 0}}, true},
		{"page", []tlsVar{{8, 1}, {4096, 0}}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var decls, body strings.Builder
			for i, v := range tt.vars {
				fmt.Fprintf(&decls, "__thread long v%d __attribute__((aligned(%d)))", i, v.align)
				if v.init != 0 {
					fmt.Fprintf(&decls, " = %d", v.init)
				}
				decls.WriteString(";\n")
				fmt.Fprintf(&body, "\tp = &v%d; put_long((long)p - tp); put(\" \"); put_long(*p); put(\"\\n\");\n", i)
			}
			objs := compileSources(t, "main", `
long filler[3] = { 1, 2, 3 };
`+decls.String()+`
unsigned long __get_tp(void);
void __init_tls(long *aux);
void _start_c(long *sp)
{
	long aux[38], i, *p, tp;
	for (i = 0; i < 38; i++) aux[i] = 0;
	p = sp + sp[0] + 2;
	while (*p) p++;
	for (p++; *p; p += 2) if (*p < 38) aux[*p] = p[1];
	__init_tls(aux);
	tp = __get_tp();
`+body.String()+`	finish();
}`, "stub", `void __init_tls(long *aux) {}`)

			stub := linkMuslArch(t, objs...)
			seg, dataAddr, _ := checkTLSLayout(t, stub, tt.vars)
			if got := seg.Vaddr%seg.Align != 0; got != tt.misaligned {
				t.Errorf("segment at %#x with alignment %d: misaligned %v, want %v", seg.Vaddr, seg.Align, got, tt.misaligned)
			}
			if gap := seg.Vaddr - (dataAddr + 24); gap >= max(seg.Align, 16) { // .data is padded to 16 bytes
				t.Errorf("%d bytes before the segment are wasted", gap)
			}

			requireProgRunner(t)
			bin := linkMuslArch(t, objs[0], requireMusl(t).archive)
			_, _, offsets := checkTLSLayout(t, bin, tt.vars)
			var want strings.Builder
			for i, v := range tt.vars {
				fmt.Fprintf(&want, "%d %d\n", offsets[i], v.init)
			}
			if got := runOutput(t, bin); got != want.String() {
				t.Errorf("with musl's __init_tls: got\n%swant\n%s", got, want.String())
			}
		})
	}
}

// checkTLSLayout checks PT_TLS of a TestTLSSegment program and the offsets in
// its code. It returns PT_TLS, the address of the initialized data, and
// each variable's distance from the thread pointer.
func checkTLSLayout(t *testing.T, bin string, vars []tlsVar) (seg elf.ProgHeader, dataAddr uint64, offsets []uint64) {
	t.Helper()
	f, err := elf.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	seg = checkTLSHeader(t, f)
	for _, p := range f.Progs {
		if p.Type == elf.PT_LOAD && p.Flags&elf.PF_W != 0 && p.Filesz > 0 {
			dataAddr = p.Vaddr
		}
	}

	// Where each variable is linked: .tdata, then .tbss.
	addr := make([]uint64, len(vars))
	next, segAlign, fileSize := seg.Vaddr, uint64(1), uint64(0)
	for _, zero := range []bool{false, true} {
		secAlign := uint64(1)
		for _, v := range vars {
			if (v.init == 0) == zero {
				secAlign = max(secAlign, v.align)
			}
		}
		segAlign = max(segAlign, secAlign)
		next = alignUp64(next, secAlign)
		for i, v := range vars {
			if (v.init == 0) == zero {
				addr[i] = alignUp64(next, v.align)
				next = addr[i] + 8
				if !zero {
					fileSize = next - seg.Vaddr
				}
			}
		}
	}
	if seg.Align != segAlign || seg.Filesz != fileSize || seg.Memsz != next-seg.Vaddr {
		t.Errorf("PT_TLS filesz %d memsz %d align %d, want %d %d %d",
			seg.Filesz, seg.Memsz, seg.Align, fileSize, next-seg.Vaddr, segAlign)
	}

	// main_tls.offset, written as in musl.
	gapAboveTP := uint64(16)
	offset := gapAboveTP
	offset += (-gapAboveTP + seg.Vaddr) & (seg.Align - 1)
	want := make([]uint64, len(vars))
	for i := range vars {
		want[i] = offset + addr[i] - seg.Vaddr
	}
	if got := tpOffsets(t, bin); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("offsets in the code %v, want %v", got, want)
	}
	return seg, dataAddr, want
}

// checkTLSHeader returns PT_TLS and checks what static_init_tls relies on: the
// program headers are in memory where the kernel says (AT_PHDR), and the image
// is in a loaded segment at the same distance in the file.
func checkTLSHeader(t *testing.T, f *elf.File) elf.ProgHeader {
	t.Helper()
	var tls []elf.ProgHeader
	mapped := func(off, vaddr, size uint64) bool {
		for _, p := range f.Progs {
			if p.Type == elf.PT_LOAD && off >= p.Off && off+size <= p.Off+p.Filesz && vaddr-p.Vaddr == off-p.Off {
				return true
			}
		}
		return false
	}
	for _, p := range f.Progs {
		switch p.Type {
		case elf.PT_TLS:
			tls = append(tls, p.ProgHeader)
		case elf.PT_LOAD, elf.PT_GNU_STACK:
		default:
			t.Errorf("unexpected program header %v", p.Type)
		}
	}
	if len(tls) != 1 {
		t.Fatalf("%d PT_TLS headers, want 1", len(tls))
	}
	if !mapped(64, linkerLoadBase+64, uint64(len(f.Progs))*56) {
		t.Error("the program headers are not in a PT_LOAD segment")
	}
	if tls[0].Filesz > 0 && !mapped(tls[0].Off, tls[0].Vaddr, tls[0].Filesz) {
		t.Error("the TLS image is not in a PT_LOAD segment")
	}
	return tls[0]
}

// tpOffsets decodes every "mrs x9, tpidr_el0; add; add" of an executable.
func tpOffsets(t *testing.T, bin string) []uint64 {
	t.Helper()
	raw, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	var offsets []uint64
	word := func(i int) uint32 {
		return uint32(raw[i]) | uint32(raw[i+1])<<8 | uint32(raw[i+2])<<16 | uint32(raw[i+3])<<24
	}
	for i := 0; i+12 <= len(raw); i += 4 {
		if word(i) != 0xd53bd049 { // mrs x9, tpidr_el0
			continue
		}
		hi, lo := word(i+4), word(i+8)
		if hi&^(0xfff<<10) != 0x91400129 || lo&^(0xfff<<10) != 0x91000129 { // add x9, x9, #imm{, lsl #12}
			t.Fatalf("mrs is followed by %#x %#x", hi, lo)
		}
		offsets = append(offsets, uint64(hi>>10&0xfff)<<12|uint64(lo>>10&0xfff))
	}
	return offsets
}

// TestTLSLinkErrors: a symbol is thread-local everywhere or nowhere.
func TestTLSLinkErrors(t *testing.T) {
	const want = "'v' is thread-local in one file and not in another"
	wantLinkError(t, want, compileSources(t, "a", "extern long v; void _start_c(long *sp) { put_long(v); }", "b", "__thread long v = 1;")...)
	wantLinkError(t, want, compileSources(t, "a", "extern long v; long *p = &v; void _start_c(long *sp) {}", "b", "__thread long v;")...)
	wantLinkError(t, want, compileSources(t, "a", "extern __thread long v; void _start_c(long *sp) { put_long(v); }", "b", "long v = 1;")...)
	wantLinkError(t, "undefined symbols", compileSources(t, "a", "extern __thread long v; void _start_c(long *sp) { put_long(v); }")...)
	wantLinkError(t, "out of range", compileSources(t, "a", `__thread long big[1 << 21]; __thread long v;
void _start_c(long *sp) { put_long(v); }`)...)
	if err := checkPlan9(&IRProgram{Globals: []IRGlobal{{Name: "v", IsThread: true}}}); err == nil {
		t.Error("-asm accepts thread-local storage")
	}
}

// muslLib is musl as far as gaston compiles it today.
type muslLib struct {
	archive, crt1 string
	failed        map[string]string // source file -> error
}

var buildMusl = sync.OnceValues(func() (*muslLib, error) {
	sel, err := muslsrc.Select("musl")
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(testTmp, "musl-")
	if err != nil {
		return nil, err
	}
	lib := &muslLib{archive: filepath.Join(dir, "libmusl.a"), failed: make(map[string]string)}
	// As cmd/muslbuild does: musl's headers say long double is double.
	defer func(old bool) { useLongDouble64 = old }(useLongDouble64)
	useLongDouble64 = true
	opts := sweepOptions{includes: muslsrc.IncludeDirs("musl", "third-party/musl/overlay"), noStdInc: true}
	files := sel.Sources(muslsrc.Build)
	errs := make([]string, len(files))
	objs := make([]string, len(files))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i, f := range files {
		// Members are found by symbol; names only need to differ.
		objs[i] = filepath.Join(dir, strings.ReplaceAll(f.Path, "/", "_")+".o")
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			errs[i] = compileUnit(muslUnit{filepath.Join("musl", f.Path), muslsrc.Defines(f.Path)}, opts, objs[i])
			<-slots
		}()
	}
	wg.Wait()
	var members []string
	for i, f := range files {
		switch {
		case errs[i] != "":
			lib.failed[f.Path] = errs[i]
		case f.Path == "crt/crt1.c":
			lib.crt1 = objs[i]
		case !strings.HasPrefix(f.Path, "crt/"):
			members = append(members, objs[i])
		}
	}
	return lib, archiveCreate(lib.archive, members)
})

// requireMusl returns the compiled musl; the test is skipped without a musl
// source tree.
func requireMusl(t *testing.T) *muslLib {
	t.Helper()
	if _, err := os.Stat("musl/src"); err != nil {
		t.Skip("no musl source tree in musl/")
	}
	lib, err := buildMusl()
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

var undefinedName = regexp.MustCompile(`'([^']+)' \(referenced by`)

// definesName reports whether a musl source file defines a function or an
// alias: in musl's style a definition starts in the first column and its line
// has no semicolon.
func definesName(t *testing.T, file, name string) bool {
	t.Helper()
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	n := regexp.QuoteMeta(name)
	return regexp.MustCompile(`(?m)^(\w[^;\n]*\b` + n + `\([^;\n]*|weak_alias\(.*\b` + n + `\);)$`).Match(src)
}

// linkMusl links a complete program with unedited musl. If that fails only
// because gaston does not compile the files that define some symbols, the test
// is skipped and the message names them.
func linkMusl(t *testing.T, objs ...string) string {
	t.Helper()
	lib := requireMusl(t)
	bin := filepath.Join(t.TempDir(), "prog")
	err := linkWithOptions(bin, nil, append(append([]string{lib.crt1}, objs...), lib.archive), linkOptions{musl: true})
	if err == nil {
		return bin
	}
	var missing []string
	for _, m := range undefinedName.FindAllStringSubmatch(err.Error(), -1) {
		found := false
		for file, why := range lib.failed {
			if definesName(t, filepath.Join("musl", file), m[1]) {
				missing = append(missing, file+": "+why)
				found = true
			}
		}
		if !found {
			t.Fatalf("no file that fails to compile accounts for '%s': %v", m[1], err)
		}
	}
	if len(missing) == 0 {
		t.Fatal(err)
	}
	t.Skipf("musl is not complete enough yet:\n%s", strings.Join(missing, "\n"))
	return ""
}

// TestTLSMusl runs the programs of testdata/tls on unedited musl, second
// threads included. The expected output is that of the host's gcc and libc.
func TestTLSMusl(t *testing.T) {
	requireInterop(t)
	for _, files := range [][]string{{"single"}, {"extern_main", "extern_defs"}, {"weak_main", "weak_defs"}, {"align"}, {"objects"}} {
		t.Run(files[0], func(t *testing.T) {
			dir := t.TempDir()
			ref := filepath.Join(dir, "ref")
			args := []string{"-w", "-pthread", "-o", ref}
			var objs []string
			for _, f := range files {
				src, obj := "testdata/tls/"+f+".c", filepath.Join(dir, f+".o")
				if err := compileObjPath(src, obj, nil); err != nil {
					t.Fatal(err)
				}
				args, objs = append(args, src), append(objs, obj)
			}
			if out, err := exec.Command("gcc", args...).CombinedOutput(); err != nil {
				t.Fatalf("gcc: %v\n%s", err, out)
			}
			if got, want := runOutput(t, linkMusl(t, objs...)), runOutput(t, ref); got != want {
				t.Errorf("got\n%swant\n%s", got, want)
			}
		})
	}
}
