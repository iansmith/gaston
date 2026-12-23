package main

import (
	"context"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// lseListing is the helpers and the entry point's test of the processor as
// assembly text, written from libgcc's lse.S and the description in
// lseatomics.go rather than from the encoders.
func lseListing() (text string, names []string) {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, "\t"+format+"\n", args...) }
	flagTest := func() {
		line("adrp x16, %s", lseFlagName)
		line("add x16, x16, :lo12:%s", lseFlagName)
		line("ldrb w16, [x16]")
		line("cbz x16, 1f")
	}
	// The 16-byte compare-and-swap, as in lse.S of GCC 14: when the comparison
	// fails it stores back what it read, which makes the pair one value.
	for _, model := range []string{"_acq_rel", "_sync"} {
		name := "__aarch64_cas16" + model
		names = append(names, name)
		fmt.Fprintf(&b, "%s:\n", name)
		flagTest()
		line("caspal x0, x1, x2, x3, [x4]")
		line("ret")
		b.WriteString("1:\tmov x16, x0\n")
		line("mov x17, x1")
		b.WriteString("2:\tldaxp x0, x1, [x4]\n")
		line("cmp x0, x16")
		line("ccmp x1, x17, #0, eq")
		line("csel x15, x2, x0, eq")
		line("csel x14, x3, x1, eq")
		line("stlxp w13, x15, x14, [x4]")
		line("cbnz x13, 2b")
		if model == "_sync" {
			line("dmb ish")
		}
		line("ret")
	}
	for _, size := range []int{1, 2, 4, 8} {
		suffix := map[int]string{1: "b", 2: "h"}[size] // of the instruction
		r := "w"                                       // the register of the object's size
		if size == 8 {
			r = "x"
		}
		for _, op := range []string{"cas", "swp", "ldadd", "ldclr", "ldeor", "ldset"} {
			for _, model := range []string{"_acq_rel", "_sync"} {
				name := fmt.Sprintf("__aarch64_%s%d%s", op, size, model)
				names = append(names, name)
				fmt.Fprintf(&b, "%s:\n", name)
				flagTest()
				switch op {
				case "cas":
					line("casal%s %s0, %s1, [x2]", suffix, r, r)
					line("ret")
					switch size {
					case 1:
						b.WriteString("1:\tubfx x16, x0, #0, #8\n")
					case 2:
						b.WriteString("1:\tubfx x16, x0, #0, #16\n")
					case 4:
						b.WriteString("1:\tmov w16, w0\n")
					default:
						b.WriteString("1:\tmov x16, x0\n")
					}
					fmt.Fprintf(&b, "2:\tldaxr%s %s0, [x2]\n", suffix, r)
					line("cmp x0, x16")
					line("b.ne 3f")
					line("stlxr%s w17, %s1, [x2]", suffix, r)
					line("cbnz x17, 2b")
					b.WriteString("3:\n")
				case "swp":
					line("swpal%s %s0, %s0, [x1]", suffix, r, r)
					line("ret")
					b.WriteString("1:\tmov x16, x0\n")
					fmt.Fprintf(&b, "2:\tldaxr%s %s0, [x1]\n", suffix, r)
					line("stlxr%s w17, %s16, [x1]", suffix, r)
					line("cbnz x17, 2b")
				default:
					combine := map[string]string{"ldadd": "add", "ldclr": "bic", "ldeor": "eor", "ldset": "orr"}[op]
					line("%sal%s %s0, %s0, [x1]", op, suffix, r, r)
					line("ret")
					b.WriteString("1:\tmov x16, x0\n")
					fmt.Fprintf(&b, "2:\tldaxr%s %s0, [x1]\n", suffix, r)
					line("%s x17, x0, x16", combine)
					line("stlxr%s w15, %s17, [x1]", suffix, r)
					line("cbnz x15, 2b")
				}
				if model == "_sync" {
					line("dmb ish")
				}
				line("ret")
			}
		}
	}
	names = append(names, "init")
	b.WriteString(`init:
	ldr x9, [sp]
	add x10, sp, #16
	lsl x9, x9, #3
	add x10, x10, x9
1:	ldr x9, [x10], #8
	cbnz x9, 1b
2:	ldp x9, x11, [x10], #16
	cbz x9, 3f
	cmp x9, #16
	b.ne 2b
	ubfx x11, x11, #8, #1
	adrp x9, ` + lseFlagName + `
	add x9, x9, :lo12:` + lseFlagName + `
	strb w11, [x9]
3:
`)
	return ".arch armv8.1-a+lse\n.text\n" + b.String(), names
}

// TestLSEHelperCode: every helper and the entry point's test of the processor
// are, word for word, what GNU as makes of lseListing.
func TestLSEHelperCode(t *testing.T) {
	requireInterop(t)
	src, names := lseListing()
	f, err := elf.Open(gasObject(t, "lse", src))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	text, err := f.Section(".text").Data()
	if err != nil {
		t.Fatal(err)
	}
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	start := map[string]int{}
	for _, s := range syms {
		start[s.Name] = int(s.Value)
	}
	end := func(i int) int {
		if i+1 < len(names) {
			return start[names[i+1]]
		}
		return len(text)
	}
	byName := map[string]muslPrim{}
	for _, p := range lsePrims {
		byName[p.name] = p
	}
	if len(lsePrims) != len(names)-1 {
		t.Errorf("%d helpers, the listing has %d", len(lsePrims), len(names)-1)
	}
	for i, name := range names {
		cb := newCodeBuilder(nil)
		if name == "init" {
			emitLSEInit(cb)
		} else if p, ok := byName[name]; ok {
			p.emit(cb)
		} else {
			t.Errorf("no helper %s", name)
			continue
		}
		if err := cb.applyFixups(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := text[start[name]:end(i)]
		if len(want) != 4*len(cb.instrs) {
			t.Errorf("%s: %d instructions, GNU as has %d", name, len(cb.instrs), len(want)/4)
			continue
		}
		for j, got := range cb.instrs {
			if w := binary.LittleEndian.Uint32(want[4*j:]); got != w {
				t.Errorf("%s: instruction %d is %#08x, GNU as has %#08x", name, j, got, w)
			}
		}
	}

	// The weaker orders are names of the acquire-and-release routine.
	for _, p := range lsePrims {
		stem, isSync := strings.CutSuffix(p.name, "_sync")
		if isSync != (len(p.aliases) == 0) {
			t.Errorf("%s has the further names %v", p.name, p.aliases)
		}
		if !isSync {
			stem = strings.TrimSuffix(p.name, "_acq_rel")
			if got, want := strings.Join(p.aliases, " "), stem+"_relax "+stem+"_acq "+stem+"_rel"; got != want {
				t.Errorf("%s: further names %s, want %s", p.name, got, want)
			}
		}
	}
}

// TestLSEHelpers: the helpers give the values libgcc's give, with the
// processor's instructions and, once the program clears the flag, with the
// exclusive sequences; the flag itself is what libgcc's constructor finds. In
// both link modes.
func TestLSEHelpers(t *testing.T) {
	requireInterop(t)
	const src = "testdata/atomics/lse_helpers.c"
	want := gccOutput(t, src)
	if !strings.Contains(want, "\nexclusive sequences\n") || strings.Contains(strings.ReplaceAll(want, "guards 0\n", ""), "guards") {
		t.Fatalf("gcc's program prints\n%s", want)
	}
	t.Run("default", func(t *testing.T) {
		dir := t.TempDir()
		obj, bin := filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
		if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
			t.Fatal(err)
		}
		if err := link(bin, []string{obj, buildLibgastonc(t)}); err != nil {
			t.Fatal(err)
		}
		if got := runOutput(t, bin); got != want {
			t.Errorf("got:\n%swant:\n%s", got, want)
		}
	})
	t.Run("musl", func(t *testing.T) {
		if got := runOutput(t, linkMusl(t, compileForMusl(t, src))); got != want {
			t.Errorf("got:\n%swant:\n%s", got, want)
		}
	})
}

// TestLSEMixedObjects: gaston's objects call the helpers as gcc's do, so the
// two compilers' objects and the two linkers combine. gcc's object names the
// helpers of all five memory orders; linked by gaston, without libgcc, it
// gets gaston's.
func TestLSEMixedObjects(t *testing.T) {
	requireInterop(t)
	dir := t.TempDir()
	gcc := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("gcc", args...).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
	}
	const src = "testdata/atomics/lse_mix_"
	gaston := func(name string) string {
		t.Helper()
		obj := filepath.Join(dir, name+"-gaston.o")
		if err := compileObjPath(src+name+".c", obj, nil); err != nil {
			t.Fatal(err)
		}
		return obj
	}
	mainGaston, opsGaston := gaston("main"), gaston("ops")
	mainGcc, opsGcc := filepath.Join(dir, "main-gcc.o"), filepath.Join(dir, "ops-gcc.o")
	gcc("-c", "-O0", "-w", "-o", mainGcc, src+"main.c")
	gcc("-c", "-O2", "-w", "-ffreestanding", "-fno-pic", "-o", opsGcc, src+"ops.c")
	for _, model := range []string{"_relax", "_acq", "_rel", "_acq_rel", "_sync"} {
		if !definesOrRefers(t, opsGcc, "__aarch64_ldadd4"+model) && !definesOrRefers(t, opsGcc, "__aarch64_ldclr4"+model) &&
			!definesOrRefers(t, opsGcc, "__aarch64_ldset4"+model) {
			t.Errorf("gcc's object calls no helper of the order %s", model)
		}
	}

	ref := filepath.Join(dir, "ref")
	gcc("-static", "-o", ref, mainGcc, opsGcc)
	want := runOutput(t, ref)
	if strings.Count(want, "\n") != 4 {
		t.Fatalf("gcc's program prints\n%s", want)
	}

	byGcc := filepath.Join(dir, "by-gcc")
	gcc("-static", "-o", byGcc, mainGaston, opsGaston)
	if got := runOutput(t, byGcc); got != want {
		t.Errorf("gaston's objects linked by gcc: got\n%swant\n%s", got, want)
	}
	lib := buildLibgastonc(t)
	for name, ops := range map[string]string{"gaston's": opsGaston, "gcc's": opsGcc} {
		bin := filepath.Join(dir, "prog")
		if err := link(bin, []string{mainGaston, ops, lib}); err != nil {
			t.Fatalf("%s operations: %v", name, err)
		}
		if got := runOutput(t, bin); got != want {
			t.Errorf("%s operations linked by gaston: got\n%swant\n%s", name, got, want)
		}
	}
}

// definesOrRefers reports whether the object at path has a symbol name.
func definesOrRefers(t *testing.T, path, name string) bool {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range syms {
		if s.Name == name {
			return true
		}
	}
	return false
}

// TestLSEOwnDefinitions: a helper and the flag that the program defines are
// the ones used, as with gcc, and the linker's other helpers read that flag.
func TestLSEOwnDefinitions(t *testing.T) {
	requireInterop(t)
	const src = "testdata/atomics/lse_own.c"
	const want = "flag 0 calls 1 was 5 n 1007 before 7 m 11 swapped 1\n"
	if os.Getenv("GASTON_CHECK_GCC") != "" {
		if got := gccOutput(t, src); got != want {
			t.Errorf("gcc's program prints %q, the test expects %q", got, want)
		}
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
		t.Errorf("got %q, want %q", got, want)
	}
	if got := runOutput(t, linkMusl(t, compileForMusl(t, src))); got != want {
		t.Errorf("musl: got %q, want %q", got, want)
	}
}

// TestLSESelection: the linker adds a helper only for a reference to it, and
// the flag (with the entry point's test) only with a helper or for a
// reference to the flag. A program without atomic operations, or with those
// that are inline, gets nothing.
func TestLSESelection(t *testing.T) {
	dir := t.TempDir()
	for _, tt := range []struct {
		body    string
		helpers string
		flag    bool
	}{
		{"x++;", "", false},
		{"__atomic_store_n(&x, __atomic_load_n(&x, 5) + 1, 5);", "", false},
		{"__atomic_fetch_nand(&x, 1, 5);", "", false},
		{"__atomic_fetch_add(&x, 1, 5);", "__aarch64_ldadd4_acq_rel", true},
		{"__sync_lock_test_and_set(&c, 1); __atomic_fetch_and(&x, 1, 5);", "__aarch64_swp1_acq_rel __aarch64_ldclr4_acq_rel", true},
		{"extern long __aarch64_cas8_sync(long, long, long *); __aarch64_cas8_sync(1, 2, &l);", "__aarch64_cas8_sync", true},
		{"extern long __aarch64_swp8_rel(long, long *); __aarch64_swp8_rel(1, &l);", "__aarch64_swp8_acq_rel", true},
		{"extern _Bool __aarch64_have_lse_atomics; x = __aarch64_have_lse_atomics;", "", true},
		{"static __int128 w; __sync_fetch_and_add(&w, 1);", "__aarch64_cas16_sync", true},
	} {
		src, path := filepath.Join(dir, "p.c"), filepath.Join(dir, "p.o")
		if err := os.WriteFile(src, []byte("int x; char c; long l;\nint main(void) { "+tt.body+" return 0; }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := compileObjPath(src, path, nil); err != nil {
			t.Fatalf("%s: %v", tt.body, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		obj, err := loadObjFromBytes(path, data)
		if err != nil {
			t.Fatal(err)
		}
		selected := selectLSEPrims([]*objFile{obj})
		var names []string
		for _, p := range selected {
			names = append(names, p.name)
		}
		if got := strings.Join(names, " "); got != tt.helpers {
			t.Errorf("%s: helpers %q, want %q", tt.body, got, tt.helpers)
		}
		if got := lseFlagWanted([]*objFile{obj}, selected); got != tt.flag {
			t.Errorf("%s: the linker supplies the flag: %v, want %v", tt.body, got, tt.flag)
		}
	}
}

// hasLSE reports whether the host's processors have the LSE instructions.
func hasLSE() bool {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if name, list, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(name) == "Features" {
			for _, f := range strings.Fields(list) {
				if f == "atomics" {
					return true
				}
			}
		}
	}
	return false
}

// TestLSEContention: sixteen threads take a test-and-set lock that lies next
// to the counters its holder increments. With exclusive sequences alone the
// holder starves (gcc -mno-outline-atomics makes a program that does not
// finish either); with the processor's instructions the program takes a
// fraction of a second and every total is exact.
func TestLSEContention(t *testing.T) {
	requireInterop(t)
	if !hasLSE() {
		t.Skip("the processor has no LSE instructions")
	}
	const src = "testdata/atomics/lse_spin.c"
	const want = "guarded 320000 c8 0 c16 7680 c32 960000 c64 -1280000 lock 0\n"
	if os.Getenv("GASTON_CHECK_GCC") != "" {
		if got := gccOutput(t, src, "-pthread"); got != want {
			t.Errorf("gcc's program prints %q, the test expects %q", got, want)
		}
	}
	bin := linkMusl(t, compileForMusl(t, src))
	for round := 0; round < 3; round++ {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		out, err := exec.CommandContext(ctx, bin).Output()
		cancel()
		if err != nil {
			t.Fatalf("round %d: %v (a timeout is a thread that starves)", round, err)
		}
		if string(out) != want {
			t.Fatalf("round %d: got %q, want %q", round, out, want)
		}
	}
}
