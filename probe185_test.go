package main

// TEMPORARY: measurements for GAST-185 on a Mac. Not to be merged.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type probeKind struct {
	name, weakC, strongC, mainC, want string
}

var probeKinds = []probeKind{
	{"text", "__attribute__((weak)) int wk(int x) { return x + 1; }\n", "int wk(int x) { return 3; }\n",
		"int printf(const char *, ...); int wk(int); int main(void) { printf(\"%d\\n\", wk(0)); return 0; }\n", "3\n"},
	{"text-after-fn", "int before(int x) { return x; }\n__attribute__((weak)) int wk(int x) { return x + 1; }\n", "int wk(int x) { return 3; }\n",
		"int printf(const char *, ...); int wk(int); int main(void) { printf(\"%d\\n\", wk(0)); return 0; }\n", "3\n"},
	{"text-leaf", "__attribute__((weak)) int wk(int x) { return 1; }\n", "int wk(int x) { return 3; }\n",
		"int printf(const char *, ...); int wk(int); int main(void) { printf(\"%d\\n\", wk(0)); return 0; }\n", "3\n"},
	{"data", "__attribute__((weak)) int wv = 11;\n", "int wv = 33;\n",
		"int printf(const char *, ...); extern int wv; int main(void) { printf(\"%d\\n\", wv); return 0; }\n", "33\n"},
	{"bss", "__attribute__((weak)) int wz;\n", "int wz = 5;\n",
		"int printf(const char *, ...); extern int wz; int main(void) { printf(\"%d\\n\", wz); return 0; }\n", "5\n"},
	{"const", "__attribute__((weak)) const int wc = 7;\n", "const int wc = 44;\n",
		"int printf(const char *, ...); extern const int wc; int main(void) { printf(\"%d\\n\", wc); return 0; }\n", "44\n"},
	{"relro", "int a = 1;\n__attribute__((weak)) int *const wp = &a;\n", "static int b = 66; int *const wp = &b;\n",
		"int printf(const char *, ...); extern int *const wp; int main(void) { printf(\"%d\\n\", *wp); return 0; }\n", "66\n"},
	{"mine", "__attribute__((weak, section(\"__DATA,__mine\"))) int wm = 1;\n", "int wm = 55;\n",
		"int printf(const char *, ...); extern int wm; int main(void) { printf(\"%d\\n\", wm); return 0; }\n", "55\n"},
	{"wtext", "__attribute__((weak, section(\"__TEXT,__wtext,regular,pure_instructions\"))) int wt(int x) { return x + 1; }\n", "int wt(int x) { return 77; }\n",
		"int printf(const char *, ...); int wt(int); int main(void) { printf(\"%d\\n\", wt(0)); return 0; }\n", "77\n"},
	{"two-weak", "__attribute__((weak)) int wk(int x) { return x + 1; }\n__attribute__((weak)) int wk2(int x) { return 2; }\n", "int wk(int x) { return 3; }\n",
		"int printf(const char *, ...); int wk(int); int wk2(int); int main(void) { printf(\"%d %d\\n\", wk(0), wk2(0)); return 0; }\n", "3 2\n"},
}

// probeAsm are files of assembly: each the weak definition with something
// before it, or nothing.
var probeAsm = []struct{ name, kind, text string }{}

func init() {
	text := func(cfi bool) string {
		s := "\t.globl _wk\n\t.weak_definition _wk\n\t.p2align 2\n_wk:\n"
		if cfi {
			s += "\t.cfi_startproc\n\tstp x29, x30, [sp, #-16]!\n\t.cfi_def_cfa_offset 16\n\t.cfi_offset w30, -8\n\t.cfi_offset w29, -16\n\tmov x29, sp\n\tmov w0, #1\n\tldp x29, x30, [sp], #16\n\tret\n\t.cfi_endproc\n"
		} else {
			s += "\tmov w0, #1\n\tret\n"
		}
		return s
	}
	prefixes := []struct{ name, text, data, bss string }{
		{"nothing", "", "", ""},
		{"local label", "gaston_start:\n", "gaston_start:\n", "gaston_start:\n"},
		{"l label", "l_start:\n", "l_start:\n", "l_start:\n"},
		{"padding", "\tbrk #1\n", "\t.long 0\n", "\t.space 4\n"},
		{"local label, padding", "gaston_start:\n\tbrk #1\n", "gaston_start:\n\t.long 0\n", "gaston_start:\n\t.space 4\n"},
		{"local function before", "_gaston_before:\n\tret\n", "_gaston_before:\n\t.long 0\n", "_gaston_before:\n\t.space 4\n"},
		{"private extern before", "\t.private_extern _gaston_pe\n_gaston_pe:\n", "\t.private_extern _gaston_pe\n_gaston_pe:\n", "\t.private_extern _gaston_pe\n_gaston_pe:\n"},
	}
	for _, p := range prefixes {
		for _, cfi := range []bool{false, true} {
			name := p.name
			if cfi {
				name += ", cfi"
			}
			probeAsm = append(probeAsm, struct{ name, kind, text string }{name, "text",
				"\t.section __TEXT,__text,regular,pure_instructions\n" + p.text + text(cfi)})
		}
		probeAsm = append(probeAsm, struct{ name, kind, text string }{p.name, "data",
			"\t.section __DATA,__data\n\t.p2align 2\n" + p.data + "\t.globl _wv\n\t.weak_definition _wv\n_wv:\n\t.long 11\n"})
		probeAsm = append(probeAsm, struct{ name, kind, text string }{p.name, "bss",
			"\t.section __DATA,__bss,zerofill\n\t.p2align 2\n" + p.bss + "\t.globl _wz\n\t.weak_definition _wz\n_wz:\n\t.space 4\n"})
	}
	// With .subsections_via_symbols and the rest alt entries.
	probeAsm = append(probeAsm, struct{ name, kind, text string }{"subsections, weak first", "text",
		"\t.section __TEXT,__text,regular,pure_instructions\n" + text(true) + "\t.subsections_via_symbols\n"})
}

func TestMacOSProbe185(t *testing.T) {
	needMac(t)
	bin := driverBin(t)
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	run := func(env []string, name string, args ...string) (string, error) {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), env...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	kinds := map[string]probeKind{}
	for _, k := range probeKinds {
		kinds[k.name] = k
		write(k.name+"-main.c", k.mainC)
		write(k.name+"-strong.c", k.strongC)
		write(k.name+"-weak.c", k.weakC)
		for _, f := range []string{"-main", "-strong"} {
			if out, err := run(nil, "cc", "-c", "-o", k.name+f+".o", k.name+f+".c"); err != nil {
				t.Fatalf("cc %s: %v\n%s", k.name+f, err, out)
			}
		}
	}
	first := func(s string) string {
		s = strings.TrimSpace(s)
		lines := strings.Split(s, "\n")
		for _, l := range lines {
			if strings.Contains(l, "duplicate") || strings.Contains(l, "error") || strings.Contains(l, "warning") {
				return strings.TrimSpace(l)
			}
		}
		if len(lines) > 0 {
			return lines[0]
		}
		return s
	}
	// link links the weak object with the kind's others, both orders, with
	// the cc of the Mac (and gaston), and says what came of it.
	link := func(k probeKind, weak string, withGaston bool) string {
		var res []string
		linkers := []string{"cc"}
		if withGaston {
			linkers = append(linkers, bin)
		}
		for _, ld := range linkers {
			for _, order := range [][]string{{k.name + "-strong.o", weak}, {weak, k.name + "-strong.o"}} {
				prog := filepath.Join(dir, "prog")
				os.Remove(prog)
				args := append([]string{"-o", prog, k.name + "-main.o"}, order...)
				if ld == bin {
					args = append([]string{macTarget}, args...)
				}
				out, err := run(nil, ld, args...)
				what := filepath.Base(ld) + ": "
				if err != nil {
					res = append(res, what+"FAILS "+first(out))
					continue
				}
				got, err := run(nil, prog)
				if err != nil || got != k.want {
					res = append(res, what+fmt.Sprintf("links, prints %q (%v), want %q", got, err, k.want))
				} else {
					res = append(res, what+"ok")
				}
				nm, _ := run(nil, "nm", "-m", prog)
				for _, l := range strings.Split(nm, "\n") {
					if strings.Contains(l, "gaston") || strings.Contains(l, "_wk") || strings.Contains(l, "l_start") {
						res = append(res, "   nm: "+strings.TrimSpace(l))
					}
				}
			}
		}
		return strings.Join(res, "\n    ")
	}
	var report []string
	for i, a := range probeAsm {
		name := fmt.Sprintf("asm%d.s", i)
		write(name, a.text)
		obj := fmt.Sprintf("asm%d.o", i)
		if out, err := run(nil, "cc", "-c", "-o", obj, name); err != nil {
			report = append(report, fmt.Sprintf("ASM %s [%s]: assembles not: %v %s", a.kind, a.name, err, first(out)))
			continue
		}
		nm, _ := run(nil, "nm", "-m", obj)
		report = append(report, fmt.Sprintf("ASM %s [%s]:\n    %s\n    object: %s", a.kind, a.name, link(kinds[a.kind], obj, false),
			strings.ReplaceAll(strings.TrimSpace(nm), "\n", " | ")))
	}
	for _, k := range probeKinds {
		for _, variant := range []string{"", "label", "pad", "padlabel"} {
			obj := fmt.Sprintf("%s-weak-%s.o", k.name, variant)
			out, err := run([]string{"GASTON_PROBE185=" + variant}, bin, macTarget, "-c", "-o", obj, k.name+"-weak.c")
			if err != nil {
				report = append(report, fmt.Sprintf("C %s [%s]: compiles not: %v %s", k.name, variant, err, first(out)))
				continue
			}
			nm, _ := run(nil, "nm", "-m", obj)
			report = append(report, fmt.Sprintf("C %s [%q]:\n    %s\n    object: %s", k.name, variant, link(k, obj, true),
				strings.ReplaceAll(strings.TrimSpace(nm), "\n", " | ")))
		}
	}
	// clang's for each kind, without subsections (a control).
	for _, k := range probeKinds {
		obj := k.name + "-weak-clang.o"
		if out, err := run(nil, "cc", "-c", "-o", obj, k.name+"-weak.c"); err != nil {
			report = append(report, fmt.Sprintf("clang %s: %v %s", k.name, err, first(out)))
			continue
		}
		report = append(report, fmt.Sprintf("clang %s:\n    %s", k.name, link(k, obj, false)))
	}
	out, _ := run(nil, "ld", "-v")
	t.Logf("PROBE185 ld: %s", first(out))
	for _, r := range report {
		t.Logf("PROBE185 %s", r)
	}
}
