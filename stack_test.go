package main

import (
	"debug/elf"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// stackFlags returns the flags of the PT_GNU_STACK headers of the program.
func stackFlags(t *testing.T, path string) []elf.ProgFlag {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var flags []elf.ProgFlag
	for _, p := range f.Progs {
		if p.Type == elf.PT_GNU_STACK {
			flags = append(flags, p.Flags)
		}
	}
	return flags
}

// TestGNUStack checks that programs have a stack that is not executable, that
// objects say they need no other, so that GNU ld does not give one either, and
// that an object which does ask for one gets what GNU ld gives it.
func TestGNUStack(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"m.c":      "int f(void); int main(void) { return f(); }\n",
		"f.c":      "int f(void) { return 0; }\n",
		"own.c":    "__attribute__((section(\".text.own\"))) int own(void) { return 1; }\nint t = 2;\n",
		"bare.s":   ".text\n.globl f\nf:\n mov w0, #0\n ret\n",
		"exec.s":   ".text\n.globl f\nf:\n mov w0, #0\n ret\n.section .note.GNU-stack,\"x\",%progbits\n",
		"thread.c": "__thread int n; int main(void) { return n; }\n",
	})
	run := func(args ...string) ran {
		t.Helper()
		got := runIn(t, dir, bin, args...)
		if got.status != 0 {
			t.Fatalf("%v: %s", args, got.stderr)
		}
		return got
	}
	const rw = elf.PF_R | elf.PF_W
	check := func(name string, want elf.ProgFlag) {
		t.Helper()
		if got := stackFlags(t, filepath.Join(dir, name)); len(got) != 1 || got[0] != want {
			t.Errorf("%s: PT_GNU_STACK %v, want one of %v", name, got, want)
		}
	}
	for _, src := range []string{"m.c", "f.c", "own.c"} {
		run("-c", src)
		obj, err := elf.Open(filepath.Join(dir, strings.TrimSuffix(src, ".c")+".o"))
		if err != nil {
			t.Fatal(err)
		}
		if s := obj.Section(".note.GNU-stack"); s == nil || s.Flags != 0 || s.Size != 0 || s.Type != elf.SHT_PROGBITS {
			t.Errorf("%s: .note.GNU-stack is %+v", src, s)
		}
		obj.Close()
	}
	run("-o", "p", "m.o", "f.o")
	check("p", rw)
	run("-o", "t", "thread.c")
	check("t", rw)

	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip("gcc not found")
	}
	gcc := func(args ...string) ran {
		t.Helper()
		got := runIn(t, dir, "gcc", args...)
		if got.status != 0 {
			t.Fatalf("gcc %v: %s", args, got.stderr)
		}
		return got
	}
	gcc("-c", "bare.s", "exec.s")
	// An object without the note asks for nothing.
	run("-o", "bare", "m.o", "bare.o")
	check("bare", rw)
	// One whose note is executable is refused: GNU ld would give the program
	// an executable stack, with a warning.
	if got := runIn(t, dir, bin, "-o", "exec", "m.o", "exec.o"); got.status == 0 ||
		!strings.Contains(got.stderr, "an executable stack") {
		t.Errorf("an executable note: status %d: %s", got.status, got.stderr)
	}
	// GNU ld does the same as gaston with an object that has no note.
	if runsNatively() {
		gcc("-nostdlib", "-static", "-Wl,-e,main", "-o", "ld-bare", "m.o", "bare.o")
		check("ld-bare", rw)
	}
}
