package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// cacheListing is the routine of clearcache.go for GNU as. It does what
// libgcc's __aarch64_sync_cache_range does, which keeps CTR_EL0 in a variable.
const cacheListing = `.text
	mrs x2, ctr_el0
	mov x3, #4
	ubfx x4, x2, #28, #1
	cbnz x4, 2f
	ubfx x4, x2, #16, #4
	lsl x4, x3, x4
	sub x5, x4, #1
	bic x5, x0, x5
1:	cmp x5, x1
	b.hs 2f
	dc cvau, x5
	add x5, x5, x4
	b 1b
2:	dsb ish
	ubfx x4, x2, #29, #1
	cbnz x4, 5f
	ubfx x4, x2, #0, #4
	lsl x4, x3, x4
	sub x5, x4, #1
	bic x5, x0, x5
3:	cmp x5, x1
	b.hs 4f
	ic ivau, x5
	add x5, x5, x4
	b 3b
4:	dsb ish
5:	isb
	ret
`

// cacheRoutine returns the instructions of the routine under name.
func cacheRoutine(t *testing.T, name string) []uint32 {
	t.Helper()
	for _, p := range cachePrims {
		if p.name == name {
			cb := newCodeBuilder(nil)
			p.emit(cb)
			if err := cb.applyFixups(); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			return cb.instrs
		}
	}
	t.Fatalf("no routine %s", name)
	return nil
}

// TestClearCacheCode: the routine is, word for word, what GNU as makes of
// cacheListing, under both of its names.
func TestClearCacheCode(t *testing.T) {
	requireInterop(t)
	f, err := elf.Open(gasObject(t, "cache", cacheListing))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	want, err := f.Section(".text").Data()
	if err != nil {
		t.Fatal(err)
	}
	if len(cachePrims) != 2 {
		t.Errorf("%d routines, want one for each of %v", len(cachePrims), cacheNames)
	}
	for _, name := range []string{"__clear_cache", "__aarch64_sync_cache_range"} {
		got := cacheRoutine(t, name)
		if len(want) != 4*len(got) {
			t.Errorf("%s: %d instructions, GNU as has %d", name, len(got), len(want)/4)
			continue
		}
		for i, w := range got {
			if ref := binary.LittleEndian.Uint32(want[4*i:]); w != ref {
				t.Errorf("%s: instruction %d is %#08x, GNU as has %#08x", name, i, w, ref)
			}
		}
	}
}

// TestClearCacheLines: the lines each loop of the routine works on, seen in
// the faults of testdata/clearcache/lines.c: the first is the line of the
// first address, by the line size of that loop's field of CTR_EL0, the range
// ends before its end address, and a loop that the processor does not need is
// not run. The program runs the routine's own instructions after the one that
// reads CTR_EL0, with the value in x2 as an argument, because the host's
// processor may need neither loop; the copy for the instruction-cache loop
// has DC CVAU in place of IC IVAU, which does not fault everywhere.
func TestClearCacheLines(t *testing.T) {
	skipEmulated(t, "cache maintenance does not fault")
	requireInterop(t)
	code := cacheRoutine(t, "__clear_cache")
	if code[0] != encMRS(regX2, sysCTR) {
		t.Fatalf("the routine begins with %#08x, not with the read of CTR_EL0 into x2", code[0])
	}
	var asm strings.Builder
	asm.WriteString(".text\n")
	for _, copy := range []struct {
		name     string
		from, to uint32
	}{
		{"data_loop", 0, 0},
		{"insn_loop", encICIVAU(regX5), encDCCVAU(regX5)},
	} {
		fmt.Fprintf(&asm, ".globl %s\n.type %s, %%function\n%s:\n", copy.name, copy.name, copy.name)
		replaced := 0
		for _, w := range code[1:] {
			if copy.from != 0 && w == copy.from {
				w = copy.to
				replaced++
			}
			fmt.Fprintf(&asm, "\t.word %#08x\n", w)
		}
		if copy.from != 0 && replaced != 1 {
			t.Fatalf("%s: IC IVAU, x5 stands %d times in the routine", copy.name, replaced)
		}
	}
	bin := filepath.Join(t.TempDir(), "lines")
	if out, err := exec.Command("gcc", "-o", bin, "testdata/clearcache/lines.c", gasObject(t, "loops", asm.String())).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, out)
	}
	// What each loop does, for either cache.
	const loop = `first line, 16 bytes: fault at byte 240 of the page before
first line, 256 bytes: fault at byte 512 of the page before
first line, begin on a line: fault at byte 512 of the page before
whole page: no fault
inside the page: no fault
one byte more: fault at byte 0 of the page after
far more: fault at byte 0 of the page after
last line of the page: no fault
empty, on a line: no fault
empty, inside a line: fault at byte 240 of the page before
end before begin: no fault
`
	want := "data cache loop\n" + loop + "instruction cache loop\n" + loop + `neither loop
not needed: no fault
both loops, as on a processor that needs them
page: no fault
into the page after: fault at byte 0 of the page after
`
	if got := runOutput(t, bin); got != want {
		t.Errorf("got:\n%swant:\n%s", got, want)
	}
}

// mmapObject is an object with the mmap that the default runtime lacks.
func mmapObject(t *testing.T) string {
	t.Helper()
	return gasObject(t, "mmap", ".text\n.globl mmap\nmmap:\n\tmov x8, #222\n\tsvc #0\n\tret\n")
}

// TestClearCache: a program that writes functions into memory and runs them
// prints what gcc's prints, with either runtime; so does one whose other file
// gcc compiled, whose call of __clear_cache gets the linker's routine.
func TestClearCache(t *testing.T) {
	requireInterop(t)
	const jit, flush = "testdata/clearcache/jit.c", "testdata/clearcache/jit_flush.c"
	want := gccOutput(t, jit, flush)
	if !strings.HasSuffix(want, "pointer, routine, other file 251000\nempty ranges\n") {
		t.Fatalf("gcc's program prints\n%s", want)
	}
	gaston := func(t *testing.T, src string) string {
		t.Helper()
		obj := filepath.Join(t.TempDir(), "p.o")
		if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
			t.Fatal(err)
		}
		return obj
	}
	run := func(t *testing.T, inputs ...string) {
		t.Helper()
		bin := filepath.Join(t.TempDir(), "p")
		if err := link(bin, append(inputs, mmapObject(t), buildLibgastonc(t))); err != nil {
			t.Fatal(err)
		}
		if got := runOutput(t, bin); got != want {
			t.Errorf("got:\n%swant:\n%s", got, want)
		}
	}
	t.Run("default", func(t *testing.T) {
		run(t, gaston(t, jit), gaston(t, flush))
	})
	t.Run("musl", func(t *testing.T) {
		if got := runOutput(t, linkMusl(t, compileForMusl(t, jit), compileForMusl(t, flush))); got != want {
			t.Errorf("got:\n%swant:\n%s", got, want)
		}
	})
	t.Run("object of gcc", func(t *testing.T) {
		obj := filepath.Join(t.TempDir(), "flush.o")
		if out, err := exec.Command("gcc", "-O2", "-c", "-o", obj, flush).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
		if !definesOrRefers(t, obj, "__clear_cache") {
			t.Fatal("gcc's object does not call __clear_cache")
		}
		run(t, gaston(t, jit), obj)
	})
}

// TestClearCacheOwn: a program with its own __clear_cache gets every call,
// the builtin's too, and the linker's routine only under the other name.
func TestClearCacheOwn(t *testing.T) {
	requireInterop(t)
	const src = "testdata/clearcache/own.c"
	want := gccOutput(t, src)
	if want != "own 3 356\n" {
		t.Fatalf("gcc's program prints\n%s", want)
	}
	dir := t.TempDir()
	obj, bin := filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
	if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
		t.Fatal(err)
	}
	if err := link(bin, []string{obj, buildLibgastonc(t)}); err != nil {
		t.Fatal(err)
	}
	if got := runOutput(t, bin); got != want {
		t.Errorf("default: got:\n%swant:\n%s", got, want)
	}
	if got := runOutput(t, linkMusl(t, compileForMusl(t, src))); got != want {
		t.Errorf("musl: got:\n%swant:\n%s", got, want)
	}
}

// TestClearCacheSelection: the linker adds the routine under the names a
// program refers to and does not define, and under no other.
func TestClearCacheSelection(t *testing.T) {
	const decls = "void __clear_cache(void *, void *); void __aarch64_sync_cache_range(void *, void *);\nchar buf[64];\n"
	dir := t.TempDir()
	for _, tt := range []struct{ src, routines string }{
		{"int main(void) { return 0; }", ""},
		{"int main(void) { __builtin___clear_cache(buf, buf + 64); return 0; }", "__clear_cache"},
		{"int main(void) { __clear_cache(buf, buf + 64); return 0; }", "__clear_cache"},
		{"void (*clear)(void *, void *) = __clear_cache; int main(void) { return 0; }", "__clear_cache"},
		{"int main(void) { __aarch64_sync_cache_range(buf, buf + 64); return 0; }", "__aarch64_sync_cache_range"},
		{"int main(void) { __clear_cache(buf, buf); __aarch64_sync_cache_range(buf, buf); return 0; }", "__clear_cache __aarch64_sync_cache_range"},
		{"void __clear_cache(void *b, void *e) { __aarch64_sync_cache_range(b, e); } int main(void) { __builtin___clear_cache(buf, buf); return 0; }", "__aarch64_sync_cache_range"},
		{"void __clear_cache(void *b, void *e) { } void __aarch64_sync_cache_range(void *b, void *e) { __clear_cache(b, e); } int main(void) { return 0; }", ""},
	} {
		src, path := filepath.Join(dir, "p.c"), filepath.Join(dir, "p.o")
		if err := os.WriteFile(src, []byte(decls+tt.src+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := compileObjPath(src, path, nil); err != nil {
			t.Fatalf("%s: %v", tt.src, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		obj, err := loadObjFromBytes(path, data)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, p := range selectHelpers([]*objFile{obj}).routines {
			names = append(names, p.name)
		}
		if got := strings.Join(names, " "); got != tt.routines {
			t.Errorf("%s: routines %q, want %q", tt.src, got, tt.routines)
		}
	}
}

// TestClearCacheBuiltin: __builtin___clear_cache is a function of two
// pointers without a value, as in gcc, which refuses these too.
func TestClearCacheBuiltin(t *testing.T) {
	for _, tt := range []struct{ name, src, want string }{
		{"no arguments", "void f(void) { __builtin___clear_cache(); }", "expects 2 args, got 0"},
		{"three arguments", "void f(char *b) { __builtin___clear_cache(b, b + 4, 7); }", "expects 2 args, got 3"},
		{"value", "int f(char *b) { return __builtin___clear_cache(b, b); }", "void"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := compileError(t, tt.src+"\n"); !strings.Contains(got, tt.want) {
				t.Errorf("got error %q, want %q", got, tt.want)
			}
			if os.Getenv("GASTON_CHECK_GCC") != "" {
				dir := t.TempDir()
				file := filepath.Join(dir, "p.c")
				if err := os.WriteFile(file, []byte(tt.src+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if out, err := exec.Command("gcc", "-c", "-o", filepath.Join(dir, "p.o"), file).CombinedOutput(); err == nil {
					t.Errorf("gcc accepts it:\n%s", out)
				}
			}
		})
	}
}

// TestClearCacheNoRuntime: the routine is the linker's and not the runtime's,
// so a program linked without the C library or with its own _start has it.
func TestClearCacheNoRuntime(t *testing.T) {
	if !runsNatively() {
		t.Skip("the programs run on a linux/arm64 host")
	}
	bin := driverBin(t)
	const body = `static char buf[64];
void _start(void) {
    __builtin___clear_cache(buf, buf + sizeof buf);
    LEAVE(42);
}
`
	dir := tree(t, map[string]string{
		"sys.c": "long __syscall1(long n, long a);\n#define LEAVE(v) __syscall1(93, v)\n" + body,
		"lib.c": "void _exit(int);\n#define LEAVE(v) _exit(v)\n" + body,
	})
	for _, args := range []string{"-nostdlib", "-musl -nostdlib", "-musl -nostartfiles", "-nostartfiles"} {
		src := "sys.c"
		if args == "-nostartfiles" {
			src = "lib.c" // picolibc's _exit, and no __syscall1
		}
		if got := runIn(t, dir, bin, append(strings.Fields(args), "-o", "a", src)...); got.status != 0 {
			t.Errorf("%s: %s", args, got.stderr)
			continue
		}
		if got := runIn(t, dir, filepath.Join(dir, "a")); got.status != 42 {
			t.Errorf("%s: status %d, want 42", args, got.status)
		}
	}
}
