package main

import (
	"debug/elf"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// muslArchOverlay is found before musl/arch/aarch64 in a musl build.
const muslArchOverlay = "third-party/musl/overlay/arch/aarch64"

func compileMuslArch(t *testing.T, name string, includes ...string) string {
	t.Helper()
	obj := filepath.Join(t.TempDir(), name+".o")
	includes = append([]string{muslArchOverlay, "testdata/musl_arch"}, includes...)
	unit := muslUnit{src: "testdata/musl_arch/" + name + ".c"}
	if class := compileUnit(unit, sweepOptions{includes: includes}, obj); class != "" {
		t.Fatal(class)
	}
	return obj
}

func linkMuslArch(t *testing.T, inputs ...string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "prog")
	if err := linkWithOptions(bin, nil, inputs, linkOptions{musl: true}); err != nil {
		t.Fatal(err)
	}
	return bin
}

// checkMuslRun runs bin and requires the exit status and that every check the
// program printed passed. It returns the lines that are not "<check> ok".
func checkMuslRun(t *testing.T, cmd *exec.Cmd, wantExit int) string {
	t.Helper()
	out, err := cmd.Output()
	exit := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("run: %v", err)
		}
		exit = ee.ExitCode()
	}
	passed := 0
	var rest []string
	for _, line := range strings.SplitAfter(string(out), "\n") {
		if strings.HasSuffix(line, " ok\n") {
			passed++
		} else if line != "" {
			rest = append(rest, line)
		}
	}
	if exit != wantExit || passed == 0 || strings.Contains(string(out), "FAIL") {
		t.Fatalf("exit %d (want %d), stdout:\n%s", exit, wantExit, out)
	}
	return strings.Join(rest, "")
}

// TestMuslArchRun runs the freestanding programs that check the linker-emitted
// primitives through the overlay headers.
func TestMuslArchRun(t *testing.T) {
	requireProgRunner(t)
	for _, tt := range []struct {
		name string
		exit int
	}{
		{"syscalls", 42},
		{"atomics", 0},
		{"atomics_contend", 0},
		{"thread_pointer", 0},
		{"weak_undef", 0},
		{"unused_extern", 0},
		{"empty_asm", 0},
		{"attr_layout", 0},
		{"math_prims", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bin := linkMuslArch(t, compileMuslArch(t, tt.name))
			if rest := checkMuslRun(t, progCmd(bin), tt.exit); rest != "" {
				t.Errorf("unexpected output %q", rest)
			}
		})
	}
}

// TestMuslFloatParams: the parameters of long double in musl's bits/float.h
// describe the long double that gaston gives a program for musl.
func TestMuslFloatParams(t *testing.T) {
	requireProgRunner(t)
	if _, err := os.Stat("musl/arch/aarch64/bits/float.h"); err != nil {
		t.Skip("no musl source tree in musl/")
	}
	defer func(old bool) { useQuad = old }(useQuad)
	useQuad = true
	bin := linkMuslArch(t, compileMuslArch(t, "float_params", "musl/arch/aarch64"))
	if rest := checkMuslRun(t, progCmd(bin), 0); rest != "" {
		t.Errorf("unexpected output %q", rest)
	}
}

// TestMuslMaxAlign: with the options of a musl build, max_align_t has the size
// and alignment gcc gives it, also where long double has 8 bytes.
func TestMuslMaxAlign(t *testing.T) {
	src := filepath.Join(t.TempDir(), "max_align.c")
	if err := os.WriteFile(src, []byte(`#define __NEED_max_align_t
#include <bits/alltypes.h>
_Static_assert(sizeof(long double) == LONG_DOUBLE, "long double");
_Static_assert(_Alignof(max_align_t) == 16, "alignment");
_Static_assert(sizeof(max_align_t) == 32, "size");
max_align_t object;
`), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func(quad, double bool) { useQuad, useLongDouble64 = quad, double }(useQuad, useLongDouble64)
	useQuad = true
	opts := sweepOptions{includes: []string{"third-party/musl/overlay/generated"}, noStdInc: true}
	for _, size := range []string{"16", "8"} {
		useLongDouble64 = size == "8"
		unit := muslUnit{src: src, defines: []string{"LONG_DOUBLE=" + size}}
		if errs := compileUnit(unit, opts, filepath.Join(t.TempDir(), "max_align.o")); errs != "" {
			t.Errorf("long double of %s bytes: %s", size, errs)
		}
	}
}

// savedRegsObj is an object with load_saved_regs(const long v[18]) and
// store_saved_regs(long v[18]), which move x19-x28 and d8-d15 from and to
// memory. C cannot say that, and code compiled by gaston leaves these registers
// alone, so a program can check that a routine preserves them.
func savedRegsObj() *objFile {
	cb := newCodeBuilder(nil)
	obj := &objFile{path: "saved_regs"}
	for _, fn := range []struct {
		name         string
		pair, fpPair func(a, b, base, off int) uint32
	}{
		{"load_saved_regs", encLDP, encLDPD},
		{"store_saved_regs", encSTP, encSTPD},
	} {
		obj.syms = append(obj.syms, lnkSym{name: fn.name, value: uint64(len(cb.instrs)) * 4,
			secName: ".text", binding: elf.STB_GLOBAL, typ: elf.STT_FUNC})
		for i := 0; i < 10; i += 2 {
			cb.emit(fn.pair(19+i, 20+i, regX0, i*8))
		}
		for i := 0; i < 8; i += 2 {
			cb.emit(fn.fpPair(8+i, 9+i, regX0, 80+i*8))
		}
		cb.emit(encRET())
	}
	for _, w := range cb.instrs {
		obj.textData = binary.LittleEndian.AppendUint32(obj.textData, w)
	}
	return obj
}

// TestMuslArchAsmRoutines runs the routines that replace musl's .s files.
func TestMuslArchAsmRoutines(t *testing.T) {
	requireProgRunner(t)
	for _, name := range []string{"setjmp", "sigsetjmp", "signal", "process", "syscall_cp"} {
		t.Run(name, func(t *testing.T) {
			if name == "process" {
				skipEmulated(t, "vfork is a fork, which shares no memory")
			}
			bin := filepath.Join(t.TempDir(), "prog")
			inputs := []string{compileMuslArch(t, name)}
			if err := linkWithOptions(bin, []*objFile{savedRegsObj()}, inputs, linkOptions{musl: true}); err != nil {
				t.Fatal(err)
			}
			checkMuslRun(t, progCmd(bin), 0)
		})
	}
}

// TestMuslArchFenv compares the FP environment routines with the reference
// output and, where gcc can run one, with a program on the host's libc.
func TestMuslArchFenv(t *testing.T) {
	requireProgRunner(t)
	want, err := os.ReadFile("testdata/musl_arch/fenv.want")
	if err != nil {
		t.Fatal(err)
	}
	if gcc, err := exec.LookPath("gcc"); err == nil && runsNatively() {
		ref := filepath.Join(t.TempDir(), "ref")
		if out, err := exec.Command(gcc, "-O0", "-frounding-math", "-DHOSTED", "-o", ref,
			"testdata/musl_arch/fenv.c", "-lm").CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
		if out, err := exec.Command(ref).Output(); err != nil || string(out) != string(want) {
			t.Errorf("fenv.want is not what the host prints (%v):\n%s", err, out)
		}
	}
	out, err := progCmd(linkMuslArch(t, compileMuslArch(t, "fenv"))).Output()
	if err != nil || string(out) != string(want) {
		t.Errorf("%v, got:\n%swant:\n%s", err, out, want)
	}
}

// TestMuslArchStart checks the _start shim: argc, argv, envp and auxv reach
// _start_c and the stack is aligned.
func TestMuslArchStart(t *testing.T) {
	if !runsNatively() {
		t.Skip("needs control over argv and the environment")
	}
	bin := linkMuslArch(t, compileMuslArch(t, "start"))
	// The kernel's initial stack depends on the argument and environment sizes.
	for _, args := range [][]string{nil, {"one"}, {"one", "two three", ""}} {
		cmd := exec.Command(bin, args...)
		cmd.Env = []string{"A=b"}
		want := "argc " + string(rune('1'+len(args))) + "\n"
		for _, a := range args {
			want += "arg " + a + "\n"
		}
		want += "env A=b\n"
		if got := checkMuslRun(t, cmd, 1+len(args)); got != want {
			t.Errorf("args %q: got %q, want %q", args, got, want)
		}
	}
}

// TestMuslArchAtomicH builds musl's own atomic.h over the overlay.
func TestMuslArchAtomicH(t *testing.T) {
	requireProgRunner(t)
	if _, err := os.Stat("musl/src/internal/atomic.h"); err != nil {
		t.Skip("vendored musl/ not present")
	}
	bin := linkMuslArch(t, compileMuslArch(t, "atomic_h", "musl/src/internal"))
	checkMuslRun(t, progCmd(bin), 0)
}

func muslCode(t *testing.T, bin string) (entry uint64, base uint64, words []uint32) {
	t.Helper()
	f, err := elf.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	seg := f.Progs[0]
	raw := make([]byte, seg.Filesz)
	if _, err := seg.ReadAt(raw, 0); err != nil {
		t.Fatal(err)
	}
	hdr := 64 + len(f.Progs)*56
	for i := hdr; i+4 <= len(raw); i += 4 {
		words = append(words, binary.LittleEndian.Uint32(raw[i:]))
	}
	return f.Entry, seg.Vaddr + uint64(hdr), words
}

// TestMuslLinkEmitsOnlyReferenced: a program that uses no primitive gets the
// _start shim and nothing else ahead of its own code.
func TestMuslLinkEmitsOnlyReferenced(t *testing.T) {
	obj := compileMuslArch(t, "minimal")
	in, err := loadObjFile(obj)
	if err != nil {
		t.Fatal(err)
	}
	entry, base, words := muslCode(t, linkMuslArch(t, obj))
	if entry != base {
		t.Errorf("entry %#x, want %#x", entry, base)
	}
	shim := []uint32{
		0xd280001d, // mov x29, #0
		0xd280001e, // mov x30, #0
		0x910003e0, // mov x0, sp
		0x927cec1f, // and sp, x0, #-16
	}
	if got, want := len(words), len(shim)+1+len(in.textData)/4; got != want {
		t.Fatalf("%d code words, want %d", got, want)
	}
	for i, w := range shim {
		if words[i] != w {
			t.Errorf("word %d: got %#08x, want %#08x", i, words[i], w)
		}
	}
	if words[len(shim)]>>26 != 0x05 {
		t.Errorf("word %d: got %#08x, want b _start_c", len(shim), words[len(shim)])
	}
}

// TestMuslLinkInputDefinitionWins: an object's definition suppresses the
// linker-emitted routine of the same name.
func TestMuslLinkInputDefinitionWins(t *testing.T) {
	requireProgRunner(t)
	bin := linkMuslArch(t, compileMuslArch(t, "own_prim"), compileMuslArch(t, "own_prim_caller"))
	checkMuslRun(t, progCmd(bin), 0)
}

// TestMuslLinkPullsStartC: symbols that only emitted routines refer to are
// resolved from archives.
func TestMuslLinkPullsStartC(t *testing.T) {
	requireProgRunner(t)
	lib := filepath.Join(t.TempDir(), "libx.a")
	if err := archiveCreate(lib, []string{compileMuslArch(t, "start_c_member")}); err != nil {
		t.Fatal(err)
	}
	out, err := progCmd(linkMuslArch(t, lib)).Output()
	if err != nil || string(out) != "from archive\n" {
		t.Fatalf("got %q, %v", out, err)
	}
}

// TestMuslLinkUndefined: in musl mode a strong undefined symbol fails the
// link, including _start_c and the picolibc runtime's functions.
func TestMuslLinkUndefined(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "prog")
	for _, tt := range []struct{ name, sym string }{
		{"undef_strong", "'not_defined_anywhere'"},
		{"own_prim_caller", "'_start_c'"},
		{"undef_picolibc", "'sbrk'"},
		{"undef_object", "'used_in_code'"},
		{"undef_object", "'used_in_data'"},
	} {
		obj := compileMuslArch(t, tt.name)
		want := tt.sym + " (referenced by " + obj + ")"
		if tt.sym == "'_start_c'" {
			want = tt.sym + " (referenced by linker-emitted '_start')"
		}
		err := linkWithOptions(bin, nil, []string{obj}, linkOptions{musl: true})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got error %v, want %s", tt.name, err, want)
		}
	}
}
