package main

import (
	"bytes"
	"debug/macho"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// macweak_test.go: a weak definition never begins its section in an object
// file for macOS (GAST-185).
//
// Apple's linker counts a weak definition twice when another file replaces
// it and the definition is the first thing of its section in a file that
// does not say MH_SUBSECTIONS_VIA_SYMBOLS. gaston's C objects do not say
// that. The writer puts padding before such a definition, enough that the
// first contents keep the alignment they had at offset 0. On any host the
// tests read the object file. On a Mac they link with cc and with gaston,
// and the program calls the other file's definition.

// macWeakKinds is a C file whose first definition of a section is weak, with
// another file that defines the same name, a main that uses it, and what
// the program prints.
var macWeakKinds = []struct {
	name, weak, strong, main, want string
}{
	{"text", "__attribute__((weak)) int wk(int x) { return x + 1; }\n",
		"int wk(int x) { return 3; }\n",
		"int printf(const char *, ...); int wk(int); int main(void) { printf(\"%d\\n\", wk(0)); return 0; }\n",
		"3\n"},
	{"text-leaf", "__attribute__((weak)) int wk(int x) { return 1; }\n",
		"int wk(int x) { return 3; }\n",
		"int printf(const char *, ...); int wk(int); int main(void) { printf(\"%d\\n\", wk(0)); return 0; }\n",
		"3\n"},
	{"data", "__attribute__((weak)) int wv = 11;\n",
		"int wv = 33;\n",
		"int printf(const char *, ...); extern int wv; int main(void) { printf(\"%d\\n\", wv); return 0; }\n",
		"33\n"},
	{"bss", "__attribute__((weak)) int wz;\n",
		"int wz = 5;\n",
		"int printf(const char *, ...); extern int wz; int main(void) { printf(\"%d\\n\", wz); return 0; }\n",
		"5\n"},
	{"const", "__attribute__((weak)) const int wc = 7;\n",
		"const int wc = 44;\n",
		"int printf(const char *, ...); extern const int wc; int main(void) { printf(\"%d\\n\", wc); return 0; }\n",
		"44\n"},
	{"relro", "int a = 1;\n__attribute__((weak)) int *const wp = &a;\n",
		"static int b = 66; int *const wp = &b;\n",
		"int printf(const char *, ...); extern int *const wp; int main(void) { printf(\"%d\\n\", *wp); return 0; }\n",
		"66\n"},
	{"named-data", "__attribute__((weak, section(\"__DATA,__mine\"))) int wm = 1;\n",
		"int wm = 55;\n",
		"int printf(const char *, ...); extern int wm; int main(void) { printf(\"%d\\n\", wm); return 0; }\n",
		"55\n"},
	{"named-text", "__attribute__((weak, section(\"__TEXT,__wtext,regular,pure_instructions\"))) int wt(int x) { return x + 1; }\n",
		"int wt(int x) { return 77; }\n",
		"int printf(const char *, ...); int wt(int); int main(void) { printf(\"%d\\n\", wt(0)); return 0; }\n",
		"77\n"},
	{"two-weak", "__attribute__((weak)) int wk(int x) { return x + 1; }\n__attribute__((weak)) int wk2(int x) { return 2; }\n",
		"int wk(int x) { return 3; }\n",
		"int printf(const char *, ...); int wk(int); int wk2(int); int main(void) { printf(\"%d %d\\n\", wk(0), wk2(0)); return 0; }\n",
		"3 2\n"},
}

// macSymOff is the offset of s in its section. debug/macho's Value is the
// address, which is 0 only in the first section of the object file.
func macSymOff(f *macho.File, s macho.Symbol) (uint64, bool) {
	if s.Sect == 0 || int(s.Sect) > len(f.Sections) {
		return 0, false
	}
	sec := f.Sections[s.Sect-1]
	if s.Value < sec.Addr {
		return 0, false
	}
	return s.Value - sec.Addr, true
}

// macWeakFirst reads f and reports every defined weak symbol that is at
// offset 0 of its section.
func macWeakFirst(t *testing.T, f *macho.File) []string {
	t.Helper()
	var at0 []string
	for _, s := range f.Symtab.Syms {
		if s.Desc&machoWeakDef == 0 {
			continue
		}
		off, ok := macSymOff(f, s)
		if ok && off == 0 {
			sec := f.Sections[s.Sect-1]
			at0 = append(at0, s.Name+" in "+sec.Seg+","+sec.Name)
		}
	}
	return at0
}

// TestMacOSWeakFirstObject: in an object file of gaston's C, no weak
// definition is at offset 0 of its section. A file whose first function is
// not weak is left as it is: the weak one is after that function. Assembly
// that does not say .subsections_via_symbols is treated the same.
func TestMacOSWeakFirstObject(t *testing.T) {
	bin := driverBin(t)
	for _, k := range macWeakKinds {
		t.Run(k.name, func(t *testing.T) {
			dir := tree(t, map[string]string{"weak.c": k.weak})
			f, _ := machoObject(t, dir, "weak.c")
			if f.Flags&machoSubsectionsViaSymbols != 0 {
				t.Error("the object file of C says that its sections may be cut at their symbols")
			}
			if at0 := macWeakFirst(t, f); len(at0) > 0 {
				t.Errorf("a weak definition begins its section: %s", strings.Join(at0, ", "))
			}
			for _, s := range f.Symtab.Syms {
				if s.Desc&machoWeakDef == 0 {
					continue
				}
				off, ok := macSymOff(f, s)
				if !ok {
					continue
				}
				sec := f.Sections[s.Sect-1]
				align := uint64(1) << sec.Align
				if off%align != 0 {
					t.Errorf("%s is at offset %#x, which is not aligned to %d", s.Name, off, align)
				}
				if off < align {
					t.Errorf("%s is at offset %#x, want at least the padding of %d bytes", s.Name, off, align)
				}
			}
		})
	}

	t.Run("after a function", func(t *testing.T) {
		dir := tree(t, map[string]string{"weak.c": "int before(int x) { return x; }\n__attribute__((weak)) int wk(int x) { return x + 1; }\n"})
		f, _ := machoObject(t, dir, "weak.c")
		if at0 := macWeakFirst(t, f); len(at0) > 0 {
			t.Errorf("a weak definition begins its section: %s", strings.Join(at0, ", "))
		}
		var before, wk *macho.Symbol
		for i := range f.Symtab.Syms {
			switch f.Symtab.Syms[i].Name {
			case "_before":
				before = &f.Symtab.Syms[i]
			case "_wk":
				wk = &f.Symtab.Syms[i]
			}
		}
		if before == nil || wk == nil {
			t.Fatal("the object file has not both _before and _wk")
		}
		beforeOff, beforeOK := macSymOff(f, *before)
		wkOff, wkOK := macSymOff(f, *wk)
		if !beforeOK || beforeOff != 0 {
			t.Errorf("_before is at offset %#x, want 0: nothing is padded when a weak definition does not begin the section", beforeOff)
		}
		if !wkOK || wkOff == 0 {
			t.Error("_wk is at offset 0")
		}
	})

	t.Run("assembly", func(t *testing.T) {
		dir := tree(t, map[string]string{"weak.s": `
	.section __TEXT,__text,regular,pure_instructions
	.globl _wk
	.weak_definition _wk
	.p2align 2
_wk:
	mov w0, #1
	ret
	.section __DATA,__data
	.globl _wv
	.weak_definition _wv
	.p2align 2
_wv:
	.long 11
`})
		obj := filepath.Join(dir, "weak.o")
		r := runIn(t, dir, bin, macTarget, "-c", "-o", obj, "weak.s")
		if r.status != 0 || r.stderr != "" {
			t.Fatalf("assembling: status %d\n%s", r.status, r.stderr)
		}
		data, err := os.ReadFile(obj)
		if err != nil {
			t.Fatal(err)
		}
		f, err := macho.NewFile(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if f.Flags&machoSubsectionsViaSymbols != 0 {
			t.Error("the file of assembly said .subsections_via_symbols, and the object does not")
		}
		if at0 := macWeakFirst(t, f); len(at0) > 0 {
			t.Errorf("a weak definition begins its section: %s", strings.Join(at0, ", "))
		}
	})

	t.Run("assembly .quad", func(t *testing.T) {
		dir := tree(t, map[string]string{"weak.s": `
	.data
	.globl _wq
	.weak_definition _wq
_wq:
	.quad 1
`})
		obj := filepath.Join(dir, "weak.o")
		r := runIn(t, dir, bin, macTarget, "-c", "-o", obj, "weak.s")
		if r.status != 0 || r.stderr != "" {
			t.Fatalf("assembling: status %d\n%s", r.status, r.stderr)
		}
		data, err := os.ReadFile(obj)
		if err != nil {
			t.Fatal(err)
		}
		f, err := macho.NewFile(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if at0 := macWeakFirst(t, f); len(at0) > 0 {
			t.Errorf("a weak definition begins its section: %s", strings.Join(at0, ", "))
		}
		found := false
		for _, s := range f.Symtab.Syms {
			if s.Name != "_wq" {
				continue
			}
			found = true
			off, ok := macSymOff(f, s)
			if !ok {
				t.Fatal("_wq is in no section")
			}
			if off%8 != 0 {
				t.Errorf("_wq is at offset %#x, which is not aligned to 8", off)
			}
			if off < 8 {
				t.Errorf("_wq is at offset %#x, want at least 8 bytes of padding", off)
			}
		}
		if !found {
			t.Error("no _wq")
		}
	})

	t.Run("assembly with subsections", func(t *testing.T) {
		dir := tree(t, map[string]string{"weak.s": `
	.section __TEXT,__text,regular,pure_instructions
	.globl _wk
	.weak_definition _wk
	.p2align 2
_wk:
	mov w0, #1
	ret
	.subsections_via_symbols
`})
		obj := filepath.Join(dir, "weak.o")
		r := runIn(t, dir, bin, macTarget, "-c", "-o", obj, "weak.s")
		if r.status != 0 || r.stderr != "" {
			t.Fatalf("assembling: status %d\n%s", r.status, r.stderr)
		}
		data, err := os.ReadFile(obj)
		if err != nil {
			t.Fatal(err)
		}
		f, err := macho.NewFile(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if f.Flags&machoSubsectionsViaSymbols == 0 {
			t.Error("the object file does not say .subsections_via_symbols")
		}
		found := false
		for _, s := range f.Symtab.Syms {
			if s.Name == "_wk" {
				found = true
				off, ok := macSymOff(f, s)
				if !ok || off != 0 {
					t.Errorf("_wk is at offset %#x, want 0: a file that may be cut at its symbols needs no padding", off)
				}
			}
		}
		if !found {
			t.Error("no _wk")
		}
	})
}

// TestMacOSWeakFirstLink: gaston's linker writes a program in which another
// file's definition replaces a weak one that would have begun its section.
func TestMacOSWeakFirstLink(t *testing.T) {
	for _, k := range macWeakKinds {
		t.Run(k.name, func(t *testing.T) {
			dir := tree(t, map[string]string{
				"main.c": k.main, "strong.c": k.strong, "weak.c": k.weak,
			})
			for _, src := range []string{"main.c", "strong.c", "weak.c"} {
				r := runIn(t, dir, driverBin(t), macTarget, "-c", "-o", src[:len(src)-1]+"o", src)
				if r.status != 0 || r.stderr != "" {
					t.Fatalf("%s: status %d\n%s", src, r.status, r.stderr)
				}
			}
			im, data := linkForTest(t, macLinkOptions{output: filepath.Join(dir, "prog"), sysroot: macLinkSDKPath(t)},
				filepath.Join(dir, "main.o"), filepath.Join(dir, "strong.o"), filepath.Join(dir, "weak.o"))
			checkMacProgram(t, im, data)
		})
	}
}

// TestMacOSRunWeakFirst: on a Mac, cc links a C file of gaston's whose first
// function is weak with another file that defines the function, and the
// program calls the other file's; the same for a weak variable, and for the
// other kinds of section. The same program linked by gaston runs as before.
func TestMacOSRunWeakFirst(t *testing.T) {
	needMac(t)
	for _, k := range macWeakKinds {
		t.Run(k.name, func(t *testing.T) {
			dir := tree(t, map[string]string{
				"main.c": k.main, "strong.c": k.strong, "weak.c": k.weak,
			})
			cc := abiClangMachO("-O0")
			gaston := abiGastonMachO(t)
			for _, src := range []string{"main.c", "strong.c"} {
				if err := cc.compile(filepath.Join(dir, src), filepath.Join(dir, src[:len(src)-1]+"o")); err != nil {
					t.Fatal(err)
				}
			}
			weak := filepath.Join(dir, "weak.o")
			if err := gaston.compile(filepath.Join(dir, "weak.c"), weak); err != nil {
				t.Fatal(err)
			}
			printsWhenLinked(t, k.want, filepath.Join(dir, "main.o"), filepath.Join(dir, "strong.o"), weak)
			printsWhenLinked(t, k.want, filepath.Join(dir, "main.o"), weak, filepath.Join(dir, "strong.o"))
		})
	}
}
