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
	// Is it that the weak definition is the first thing of its section?
	write("n1.s", ".text\n.p2align 2\n_first:\n ret\n.globl _wk\n.weak_definition _wk\n_wk:\n mov w0, #1\n ret\n")
	write("n2.s", ".text\n.globl _wk\n.weak_definition _wk\n.p2align 2\n_wk:\n mov w0, #1\n ret\n")
	write("n3.c", "int first(void) { return 0; }\n__attribute__((weak)) int wk(int x) { return 1; }\n")
	write("n4.c", "int use(int *);\nint first(void) { return 0; }\n__attribute__((weak)) int wk(int x) { int a[12]; a[0] = x; return a[0]; }\n")
	write("n5.c", "__attribute__((weak)) int wk(int x) { return 1; }\n")
	sh("assemble", "cc -c n1.s n2.s")
	for _, n := range []string{"n3", "n4", "n5"} {
		gastonLinks(t, filepath.Join(dir, n+".o"), "-c", filepath.Join(dir, n+".c"))
	}
	for _, w := range []struct{ name, what string }{
		{"n1", "Apple's assembler, a function before the weak one"}, {"n2", "Apple's assembler, the weak one first"},
		{"n3", "gaston's C, a function before the weak one"}, {"n4", "gaston's C, a function before the weak one, which has an entry of __eh_frame"},
		{"n5", "gaston's C, the weak one first"},
	} {
		sh(w.what, "cc -o "+w.name+".prog main.o strong.o "+w.name+".o && ./"+w.name+".prog; echo status $?")
		sh(w.what, "test -f "+w.name+".prog && { nm -n "+w.name+".prog; objdump --macho --unwind-info "+w.name+".prog | grep -E 'function offset|encoding'; dwarfdump --eh-frame "+w.name+".prog | grep -E 'FDE|CIE'; }")
		sh(w.what+", the object", "nm -m "+w.name+".o")
	}
}
