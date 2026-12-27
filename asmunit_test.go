package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestStrictAsmTemplates: what the assembler refuses in the asm of a C file is
// reported once, at its own file and line, and nothing else is.
func TestStrictAsmTemplates(t *testing.T) {
	const (
		dir  = "testdata/strict_asm/"
		bork = ": asm: unknown instruction 'bork' (line 1, column 1 of the template)\n"
	)
	bin := driverBin(t)
	for name, want := range map[string]string{
		"statement": dir + "statement.c:6: asm: unexpected '(' (line 1, column 20 of the template)\n" +
			dir + "statement.c:10" + bork + dir + "statement.c:11" + bork,
		"header": dir + "header.c:3" + bork + dir + "in_header.h:1" + bork +
			dir + "in_header.h:6: note: in expansion of macro 'NOP'\n",
		"file_scope": "",
	} {
		obj := filepath.Join(t.TempDir(), "a.o")
		out, err := exec.Command(bin, "-c", "-o", obj, dir+name+".c").CombinedOutput()
		if string(out) != want || (err == nil) != (want == "") {
			t.Errorf("%s: %v\n%s\nwant\n%s", name, err, out, want)
		}
	}
}

// TestAsmUnreached: an asm that nothing reaches is dropped, whatever is wrong
// with its template or the places of its operands, as by gcc.
func TestAsmUnreached(t *testing.T) {
	bin := driverBin(t)
	for _, tt := range []struct {
		body string
		ok   bool
	}{
		{`if (0) asm("bork");`, true},
		{`if (1) return; asm("bork");`, true},
		{`return; asm("" : "+r"(x)); asm("bork" :: "r"(x));`, true},
		{`while (0) asm("bork" :: "i"(x));`, true},
		{`if (__builtin_constant_p(x)) asm("# %0" :: "i"(x)); else asm("# %0" :: "r"(x));`, true},
		{`if (sizeof(x) == 4) asm("mov w0, %w0" :: "r"(x) : "x0"); else asm("bork %0" :: "I"(x));`, true},
		{`if (0) { l: asm("bork"); } else goto l;`, false},
		{`if (x) asm("bork");`, false},
		{`if (0) asm("nop" :: "r"(nowhere));`, false},
	} {
		dir := tree(t, map[string]string{"a.c": "void f(int x) { " + tt.body + " }\n"})
		if r := runIn(t, dir, bin, "-c", "a.c"); (r.status == 0) != tt.ok {
			t.Errorf("%s: exit %d, %s", tt.body, r.status, r.stderr)
		}
		if checkGcc() {
			if r := runIn(t, dir, "gcc", "-w", "-c", "a.c"); (r.status == 0) != tt.ok {
				t.Errorf("gcc: %s: exit %d, %s", tt.body, r.status, r.stderr)
			}
		}
	}
}

// TestAsmUnitObject: the object of a C file with assembler text: bindings,
// visibility, types, relocations and the marks of data in code.
func TestAsmUnitObject(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": `
asm(".globl exported\n.hidden secret\n.weak weakened\n.set second, weakened\n.type fromasm, %function\nfromasm: ret\n.size fromasm, .-fromasm");
__attribute__((used)) static int exported(void) { asm(".inst 0xd503201f\n.word 1\nnop"); return 1; }
int secret = 1;
void weakened(void) { asm("b fromasm\nb elsewhere\nb.eq elsewhere\n.pushsection __table,\"a\"\n.word 1f - .\n.popsection\n1:"); }
`})
	if r := runIn(t, dir, bin, "-c", "a.c"); r.status != 0 {
		t.Fatal(r.stderr)
	}
	out, err := exec.Command("readelf", "-sWr", filepath.Join(dir, "a.o")).CombinedOutput()
	if err != nil {
		t.Skipf("readelf: %v", err)
	}
	var got []string
	sizes := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		switch {
		case len(f) == 8 && strings.HasSuffix(f[0], ":") && f[0] != "Num:" && f[3] != "SECTION":
			got = append(got, strings.Join(append(f[3:6:6], f[7]), " "))
			sizes[f[7]] = f[2]
		case len(f) > 4 && strings.HasPrefix(f[2], "R_AARCH64"):
			got = append(got, f[2]+" "+f[4])
		}
	}
	want := `R_AARCH64_JUMP26 elsewhere
R_AARCH64_CONDBR19 elsewhere
R_AARCH64_PREL32 .text
NOTYPE LOCAL DEFAULT $x
NOTYPE LOCAL DEFAULT $d
NOTYPE LOCAL DEFAULT $x
FUNC LOCAL DEFAULT second
FUNC LOCAL DEFAULT fromasm
FUNC GLOBAL DEFAULT exported
OBJECT GLOBAL HIDDEN secret
FUNC WEAK DEFAULT weakened
NOTYPE GLOBAL DEFAULT elsewhere`
	if strings.Join(got, "\n") != want {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), want)
	}
	if sizes["fromasm"] != "4" || sizes["second"] != sizes["weakened"] {
		t.Errorf("sizes %v", sizes)
	}
}
