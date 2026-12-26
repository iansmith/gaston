package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAsmPreprocessor: the text that the assembler gets of a .S file has the
// words that gcc's has, and lines where that has them.
func TestAsmPreprocessor(t *testing.T) {
	requireAssembler(t)
	bin := driverBin(t)
	words := func(text string) (out []string) {
		for _, line := range strings.Split(text, "\n") {
			line = strings.ReplaceAll(line, `\ `, `\`) // gcc parts a backslash from what a macro made
			if fields := strings.Fields(line); len(fields) > 0 && !(strings.HasPrefix(line, "# ") && strings.Contains(line, `"`)) && fields[0] != "#pragma" {
				out = append(out, strings.Join(fields, " "))
			}
		}
		return out
	}
	want := runIn(t, "testdata/as", "gcc", "-E", "text.S")
	got := runIn(t, "testdata/as", bin, "-E", "text.S")
	if a, b := strings.Join(words(want.stdout), " "), strings.Join(words(got.stdout), " "); want.status != 0 || got.status != 0 || a != b {
		t.Errorf("gaston -E:\n%s\n%s\ngcc -E:\n%s", b, got.stderr, a)
	}
}

// TestAsmCommand: the ways to name an assembler source, and the options for one.
func TestAsmCommand(t *testing.T) {
	requireAssembler(t)
	bin := driverBin(t)
	unit, err := os.ReadFile("testdata/as/unit.S")
	if err != nil {
		t.Fatal(err)
	}
	header, err := os.ReadFile("testdata/as/unit.h")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"unit.S": string(unit), "h/unit.h": string(header), "plain.s": "f: mov w0, #1\n ret\n# it's a comment\n", "odd.txt": "g: ret\n",
		"include.s": ".include \"more.s\"\n.incbin \"data.bin\", 1, 2\n.if X\nnop\n.endif\n", "i/more.s": "add x0, x0, #X\n", "data.bin": "abcd",
		"bad.S": "\n#define M nosuch x0\nnop\n\tM\n", "bad.s": "nop\n.macro m\nnop\nbad x0\n.endm\nm\n", "warn.s": ".byte 256\n",
		"main.c": "int two(void);\nint one(void);\nint main(void) { return one() + two() - 3; }\n",
		"one.S":  "#define F(n) .globl n; .type n, %function; n\nF(one): mov w0, #1; ret\n", "two.s": ".globl two\ntwo: mov w0, #2\nret\n",
	}
	for _, args := range [][]string{
		{"-c", "-Ih", "-DVALUE=3", "unit.S"}, {"-c", "-Ih", "-DVALUE=3", "-DNOT_THIS", "-UNOT_THIS", "unit.S"}, {"-c", "plain.s"},
		{"-c", "-x", "assembler", "odd.txt"}, {"-c", "-x", "assembler-with-cpp", "odd.txt"}, {"-c", "-x", "assembler-with-cpp", "-Ih", "-DVALUE=3", "-std=c99", "unit.S"},
		{"-c", "-Wa,-Ii,--defsym,X=5", "include.s"}, {"-c", "-Wa,-I,i", "-Wa,--defsym", "-Wa,X=0", "include.s"}, {"-c", "-Wa,--noexecstack", "plain.s"},
		{"-c", "-Wa,--noexecstack", "-Ih", "-DVALUE=3", "unit.S"}, {"-c", "-Wa,--execstack", "plain.s"}, {"-c", "-Wa,-march=armv8-a+crypto", "plain.s"}, {"-c", "-Xassembler", "--noexecstack", "plain.s"},
		{"-c", "-Wa,--fatal-warnings", "warn.s"}, {"-c", "-Wa,-W", "warn.s"}, {"-c", "-Wa,--nosuch", "plain.s"}, {"-c", "bad.S"}, {"-c", "bad.s"}, {"-c", "nosuch.s"},
	} {
		dir := tree(t, files)
		want := runIn(t, dir, "gcc", append([]string{"-o", "want.o"}, args...)...)
		got := runIn(t, dir, bin, append([]string{"-o", "got.o"}, args...)...)
		if want.status != 0 || got.status != 0 {
			if (want.status == 0) != (got.status == 0) {
				t.Errorf("%v: exit %d, %s\ngcc %d, %s", args, got.status, got.stderr, want.status, want.stderr)
			}
			if _, err := os.Stat(filepath.Join(dir, "got.o")); err == nil {
				t.Errorf("%v: an object in spite of the error", args)
			}
			continue
		}
		a, err := os.ReadFile(filepath.Join(dir, "want.o"))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, "got.o"))
		if err != nil {
			t.Fatal(err)
		}
		if diff := compareObjects(a, b); diff != "" {
			t.Errorf("%v: %s", args, diff)
		}
	}
	dir := tree(t, files)
	for _, tt := range []struct{ file, want string }{
		{"bad.S", "bad.S:4: error: unknown instruction 'nosuch'\n"},
		{"bad.s", "bad.s:6: error: unknown instruction 'bad' (in macro m)\n"},
	} {
		if r := runIn(t, dir, bin, "-c", tt.file); r.stderr != tt.want {
			t.Errorf("%s: %q, want %q", tt.file, r.stderr, tt.want)
		}
	}
	// Among the inputs of a link, with the rules for make.
	if r := runIn(t, dir, bin, "-MD", "-o", "prog", "main.c", "one.S", "two.s"); r.status != 0 {
		t.Fatal(r.stderr)
	}
	if r := runIn(t, dir, "./prog"); r.status != 0 {
		t.Errorf("exit %d", r.status)
	}
	if r := runIn(t, dir, bin, "-E", "-x", "assembler-with-cpp", "-Ih", "-DVALUE=3", "-MD", "-MF", "rule.d", "unit.S"); r.status != 0 {
		t.Error(r.stderr)
	} else if rule, err := os.ReadFile(filepath.Join(dir, "rule.d")); err != nil || !strings.Contains(string(rule), "unit.S h/unit.h") {
		t.Errorf("rule %q, %v", rule, err)
	}
	if r := runIn(t, dir, bin, "-c", "-Ih", "-DVALUE=3", "-MMD", "unit.S"); r.status != 0 {
		t.Error(r.stderr)
	} else if rule, _ := os.ReadFile(filepath.Join(dir, "unit.d")); string(rule) != "unit.o: unit.S h/unit.h\n" {
		t.Errorf("rule %q", rule)
	}
}
