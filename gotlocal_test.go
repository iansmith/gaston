package main

import (
	"os/exec"
	"strings"
	"testing"
)

// TestGotOfLocalLabel: an assembler writes the address of a local label through
// the global offset table as that of the label's section and an addend. GMP's
// assembly has its tables so.
func TestGotOfLocalLabel(t *testing.T) {
	b := newDynBench(t)
	compilers := []string{b.gaston}
	if b.gcc {
		compilers = append(compilers, "gcc")
	}
	for _, cc := range compilers {
		lib := b.object(cc, "table", `
__asm__(".section .rodata\n .word 5\n.Ltab: .word 40\n .word 7\ntab2: .word 2\n .text\n"
	".globl f\nf: adrp x1, :got:.Ltab\n ldr x1, [x1, #:got_lo12:.Ltab]\n"
	"adrp x2, :got:tab2\n ldr x2, [x2, #:got_lo12:tab2]\n ldr w0, [x1]\n ldr w2, [x2]\n add w0, w0, w2\n ret");`, "-fPIC")
		b.link(b.gaston, "-shared", "-o", "lib.so", lib, "-Wl,-soname,lib.so")
		main := b.object(b.gaston, "main", `int printf(const char *, ...); int fflush(void *); int f(void);
int main(void) { printf("%d\n", f()); fflush(0); return 0; }`, "-fPIE")
		b.program("-pie", main, "lib.so")
		b.run("in a library, by "+cc, "42\n")
		b.program("-pie", main, lib)
		b.run("in the program, by "+cc, "42\n")
	}
}

// TestThreadModel: configure scripts read this line of -v.
func TestThreadModel(t *testing.T) {
	bin := driverBin(t)
	for arg, want := range map[string]string{"-musl": "posix", "": "single"} {
		out, err := exec.Command(bin, strings.Fields(arg+" -v")...).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "\nThread model: "+want+"\n") {
			t.Errorf("%s -v: %v\n%s", arg, err, out)
		}
	}
}
