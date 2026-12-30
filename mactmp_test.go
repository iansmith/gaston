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
	look := func(what, prog string) {
		show(what, "nm", "-n", prog)
		show(what, "objdump", "--macho", "--unwind-info", prog)
		show(what, "objdump", "--dwarf=frames", prog)
		show(what, "sh", "-c", "otool -l "+prog+" | grep -E 'sectname|segname' | paste - - ")
	}
	c1 := write("c1.c", "int use(int *);\n__attribute__((weak)) int wk(int x) { int a[12]; a[0] = x; return use(a) + 1; }\nint main(void) { return wk(1) != 3; }\n")
	c2 := write("c2.c", "int use(int *p) { return p[0]; }\nint wk(int x) { int a[64]; a[0] = x; return use(a) + 2; }\n")
	gastonLinks(t, filepath.Join(dir, "c1.o"), "-c", c1)
	gastonLinks(t, filepath.Join(dir, "c2.o"), "-c", c2)
	show("which linker", "ld", "-v")
	show("weak, gaston's objects", "cc", "-o", "weak", "c1.o", "c2.o")
	look("weak, gaston's objects", "weak")
	show("weak, gaston's objects", "sh", "-c", "./weak; echo status $?")
	show("weak, gaston's objects, the strong one first", "cc", "-o", "weakr", "c2.o", "c1.o")
	look("weak, gaston's objects, the strong one first", "weakr")
	show("weak, gaston's objects, the old linker", "cc", "-Wl,-ld_classic", "-o", "weako", "c1.o", "c2.o")
	look("weak, gaston's objects, the old linker", "weako")
	show("weak, gaston's objects", "sh", "-c", "nm -m c1.o; otool -hv c1.o; otool -rv c1.o")
	// The weak one in a file of its own, called from another.
	c3 := write("c3.c", "int use(int *);\n__attribute__((weak)) int wk(int x) { int a[12]; a[0] = x; return use(a) + 1; }\n")
	c4 := write("c4.c", "int wk(int);\nint main(void) { return wk(1) != 3; }\n")
	gastonLinks(t, filepath.Join(dir, "c3.o"), "-c", c3)
	gastonLinks(t, filepath.Join(dir, "c4.o"), "-c", c4)
	show("weak alone in its file", "cc", "-o", "weak3", "c3.o", "c4.o", "c2.o")
	look("weak alone in its file", "weak3")
	show("weak alone in its file, strong first", "cc", "-o", "weak4", "c4.o", "c2.o", "c3.o")
	look("weak alone in its file, strong first", "weak4")
	show("weak, clang's objects", "cc", "-femit-dwarf-unwind=always", "-o", "weakc", c1, c2)
	look("weak, clang's objects", "weakc")
	show("weak, clang's objects", "sh", "-c", "./weakc; echo status $?")
	show("weak, clang's weak and gaston's strong", "sh", "-c", "cc -femit-dwarf-unwind=always -c -o c1c.o "+c1+" && cc -o weakm c1c.o c2.o")
	look("weak, clang's weak and gaston's strong", "weakm")
	show("weak, gaston's weak and clang's strong", "sh", "-c", "cc -femit-dwarf-unwind=always -c -o c2c.o "+c2+" && cc -o weakn c1.o c2c.o")
	look("weak, gaston's weak and clang's strong", "weakn")

	write("wa.s", ".text\n.globl _main\n_main:\n .cfi_startproc\n stp x29, x30, [sp, #-16]!\n .cfi_def_cfa_offset 16\n bl _impl\n ldp x29, x30, [sp], #16\n mov w0, #0\n ret\n .cfi_endproc\n"+
		".weak_definition _w\n.globl _w\n_impl:\n_w:\n .cfi_startproc\n sub sp, sp, #16\n .cfi_def_cfa_offset 16\n add sp, sp, #16\n ret\n .cfi_endproc\n")
	write("wb.s", ".text\n.globl _w\n_w:\n .cfi_startproc\n ret\n .cfi_endproc\n")
	show("same place", "cc", "-o", "same", "wa.s", "wb.s")
	look("same place", "same")

	write("zero.s", ".text\n.globl _main\n_main:\n .cfi_startproc\n mov w0, #0\n ret\n .cfi_endproc\n_g:\n .cfi_startproc\n .cfi_endproc\n_h:\n ret\n")
	show("zero length", "cc", "-o", "zero", "zero.s")
	look("zero length", "zero")

	abs, err := filepath.Abs("testdata/mac/unwind_stack.c")
	if err != nil {
		t.Fatal(err)
	}
	gastonLinks(t, filepath.Join(dir, "stack.o"), "-c", abs)
	show("-no_compact_unwind", "cc", "-Wl,-no_compact_unwind", "-o", "nocu", "stack.o")
	look("-no_compact_unwind", "nocu")
	show("-no_compact_unwind", "sh", "-c", "./nocu; echo status $?; ./nocu handler; echo status $?")
	show("-no_compact_unwind, the old linker", "cc", "-Wl,-ld_classic", "-Wl,-no_compact_unwind", "-o", "nocuold", "stack.o")
	look("-no_compact_unwind, the old linker", "nocuold")
	show("-no_compact_unwind, the old linker", "sh", "-c", "./nocuold; echo status $?")

	throwSrc, _ := filepath.Abs("testdata/mac/unwind_throw.cc")
	throughSrc, _ := filepath.Abs("testdata/mac/unwind_through.c")
	gastonLinks(t, filepath.Join(dir, "through.o"), "-c", throughSrc)
	show("exception", "c++", "-O2", "-c", "-o", "throw.o", throwSrc)
	show("exception, -no_compact_unwind", "c++", "-Wl,-no_compact_unwind", "-o", "exc", "throw.o", "through.o")
	show("exception, -no_compact_unwind", "sh", "-c", "./exc; echo status $?")
	show("exception, -no_compact_unwind", "sh", "-c", "otool -l exc | grep -E 'sectname|segname' | paste - - ")
}
