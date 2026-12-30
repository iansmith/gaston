package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMacOSTmpMeasure prints what Apple's linker does with a few inputs. It
// is here for one run of the job and is removed again.
func TestMacOSTmpMeasure(t *testing.T) {
	needMac(t)
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
		return p
	}
	show := func(what string, name string, args ...string) {
		r := runIn(t, dir, name, args...)
		t.Logf("== %s: %s %s: status %d\n%s%s", what, name, strings.Join(args, " "), r.status, r.stdout, r.stderr)
	}
	sh := func(what, cmd string) { show(what, "sh", "-c", cmd) }
	write("main.c", "int wk(int);\nint main(void) { return wk(1) != 3; }\n")
	write("strong.c", "int wk(int x) { return 3; }\n")
	sh("the rest of the program", "cc -c main.c strong.c")
	const (
		head  = ".text\n.globl _wk\n.weak_definition _wk\n.p2align 2\n_wk:\n .cfi_startproc\n"
		dwarf = " sub sp, sp, #32\n stp x29, x30, [sp]\n mov x29, sp\n .cfi_def_cfa w29, 32\n .cfi_offset w30, -24\n .cfi_offset w29, -32\n" +
			" mov w0, #1\n ldp x29, x30, [sp]\n add sp, sp, #32\n ret\n .cfi_endproc\n"
		compact = " stp x29, x30, [sp, #-16]!\n mov x29, sp\n .cfi_def_cfa w29, 16\n .cfi_offset w30, -8\n .cfi_offset w29, -16\n" +
			" mov w0, #1\n ldp x29, x30, [sp], #16\n ret\n .cfi_endproc\n"
		bare = ".text\n.globl _wk\n.weak_definition _wk\n.p2align 2\n_wk:\n mov w0, #1\n ret\n"
	)
	write("w1.s", head+dwarf)
	write("w2.s", head+dwarf+".subsections_via_symbols\n")
	write("w3.s", head+compact)
	write("w8.s", bare)
	write("w4.s", head+dwarf)
	write("w5.s", head+dwarf+".subsections_via_symbols\n")
	// The same with the function named by another label in the entry.
	write("w9.s", ".text\n.globl _wk\n.weak_definition _wk\n.p2align 2\n_wk:\nLwk:\n mov w0, #1\n ret\nLend:\n"+
		".section __TEXT,__eh_frame,coalesced,no_toc+strip_static_syms+live_support\nEH_frame0:\n.long 16, 0\n.byte 1, 0x7a, 0x52, 0, 1, 0x78, 30, 1, 0x10, 12, 31, 0\n"+
		".long 28\n.long . - EH_frame0\n.quad _wk - .\n.quad 8\n.byte 0, 0x44, 0x0e, 0x10, 0, 0, 0, 0\n"+
		".section __LD,__compact_unwind,regular,debug\n.quad _wk\n.long 8, 0x03000000\n.quad 0, 0\n")
	write("cw.c", "int use(int *);\n__attribute__((weak)) int wk(int x) { int a[12]; a[0] = x; return a[0]; }\n")
	write("cl.c", "__attribute__((weak)) int wk(int x) { return 1; }\n")
	sh("assemble", "cc -c w1.s w2.s w3.s w8.s w9.s")
	gastonLinks(t, filepath.Join(dir, "w4.o"), "-c", filepath.Join(dir, "w4.s"))
	gastonLinks(t, filepath.Join(dir, "w5.o"), "-c", filepath.Join(dir, "w5.s"))
	gastonLinks(t, filepath.Join(dir, "cw.o"), "-c", filepath.Join(dir, "cw.c"))
	gastonLinks(t, filepath.Join(dir, "cl.o"), "-c", filepath.Join(dir, "cl.c"))
	for _, w := range []struct{ name, what string }{
		{"w1", "Apple's assembler, an entry of __eh_frame"}, {"w2", "the same with .subsections_via_symbols"},
		{"w3", "Apple's assembler, a compact frame"}, {"w8", "Apple's assembler, no entry"},
		{"w4", "gaston's assembler, an entry of __eh_frame"}, {"w5", "the same with .subsections_via_symbols"},
		{"w9", "an entry written out"},
		{"cw", "gaston's C, an entry of __eh_frame"}, {"cl", "gaston's C, a compact frame"},
	} {
		sh(w.what, "cc -o "+w.name+".prog main.o strong.o "+w.name+".o && ./"+w.name+".prog; echo status $?")
		sh(w.what+", the weak one first", "cc -o "+w.name+".prog2 "+w.name+".o main.o strong.o && ./"+w.name+".prog2; echo status $?")
		sh(w.what, "test -f "+w.name+".prog && { nm -n "+w.name+".prog; objdump --macho --unwind-info "+w.name+".prog | grep -E 'function offset|encoding'; dwarfdump --eh-frame "+w.name+".prog | grep -E 'FDE|CIE'; }")
		sh(w.what+", the object", "otool -hv "+w.name+".o | tail -1; nm -m "+w.name+".o; otool -rv "+w.name+".o; objdump --macho --unwind-info "+w.name+".o | grep -E 'start|encoding'; otool -l "+w.name+".o | grep -E 'sectname|flags|align' | paste - - - ")
	}
	sh("gaston's C, without the table", "cc -Wl,-no_compact_unwind -o cwn.prog main.o strong.o cw.o; echo status $?")
	sh("gaston's C, the old linker", "cc -Wl,-ld_classic -o cwo.prog main.o strong.o cw.o && ./cwo.prog; echo status $?; dwarfdump --eh-frame cwo.prog | grep -E 'FDE|CIE'")
	sh("what the linker says of it", "cc -Wl,-v -Wl,-warn_weak_exports -o cwv.prog main.o strong.o cw.o 2>&1 | tail -20")
	sh("the bytes of gaston's C", "otool -s __TEXT __eh_frame cw.o; otool -s __LD __compact_unwind cw.o; otool -s __TEXT __eh_frame w1.o; otool -s __LD __compact_unwind w1.o")
}
