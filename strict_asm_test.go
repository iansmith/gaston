package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// parseStrict preprocesses and parses testdata/strict_asm/<name>.c and returns
// the diagnostics as "file:line: message", without the source context.
func parseStrict(t *testing.T, name string, strict bool) []string {
	t.Helper()
	path := "testdata/strict_asm/" + name + ".c"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = saved }()

	pp := newPreprocessor(nil, nil)
	if strict {
		pp.enableStrictAsm()
	}
	src, ppErr := pp.Preprocess(string(raw), path)
	lex := newLexer(src, path)
	lex.strictAsm = strict
	yyParse(lex)
	w.Close()
	out, _ := io.ReadAll(r)
	if ppErr != nil {
		t.Fatal(ppErr)
	}

	var diags []string
	context := regexp.MustCompile(` \[before: .*`)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line != "" {
			diags = append(diags, context.ReplaceAllString(line, ""))
		}
	}
	if len(diags) != lex.errors {
		t.Errorf("%d diagnostics but %d errors counted", len(diags), lex.errors)
	}
	return diags
}

// TestStrictAsm: strict mode reports every asm construct once, at its own file
// and line, and nothing else; the default mode still discards what it did.
func TestStrictAsm(t *testing.T) {
	const (
		dir      = "testdata/strict_asm/"
		inline   = "inline asm is not supported"
		register = "register variable bound with __asm__ is not supported"
		label    = "asm label on a declaration is not supported"
	)
	for _, tt := range []struct {
		name string
		want []string
	}{
		{"ok", nil},
		{"statement", []string{dir + "statement.c:6: " + inline, dir + "statement.c:10: " + inline}},
		{"header", []string{dir + "in_header.h:6: " + inline, dir + "header.c:3: " + inline}},
		{"file_scope", []string{dir + "file_scope.c:1: " + inline}},
		{"empty_template", nil},
		{"empty_template_out", []string{
			dir + `empty_template_out.c:4: inline asm with an empty template leaves output operand "=r" undefined`,
			dir + `empty_template_out.c:5: inline asm with an empty template leaves output operand "=&r" undefined`,
			dir + "empty_template_out.c:6: asm output operand is not an lvalue",
			dir + `empty_template_out.c:7: asm input operand has output constraint "=r"`}},
		{"bare", []string{dir + "bare.c:3: " + inline}},
		{"register_var", []string{dir + "register_var.c:3: " + register, dir + "register_var.c:4: " + register}},
		{"label", []string{dir + "label.c:1: " + label, dir + "label.c:2: " + label, dir + "label.c:3: " + label}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := parseStrict(t, tt.name, true)
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("strict:\n  got  %q\n  want %q", got, tt.want)
			}
			if got := parseStrict(t, tt.name, false); len(got) != 0 {
				t.Errorf("default mode: unexpected diagnostics %q", got)
			}
		})
	}
}

// TestStrictAsmFlag drives the switch through the command line, in both the
// compile-only and the compile-and-link paths.
func TestStrictAsmFlag(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "gaston")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	src, obj := "testdata/strict_asm/header.c", filepath.Join(dir, "h.o")
	for _, args := range [][]string{
		{"-strict-asm", "-c", "-o", obj, src},
		{"-strict-asm", "-musl", "-o", filepath.Join(dir, "h"), src},
	} {
		out, err := exec.Command(bin, args...).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "testdata/strict_asm/in_header.h:6: ") {
			t.Errorf("%v: err %v, output:\n%s", args, err, out)
		}
	}
	if _, err := os.Stat(obj); err == nil {
		t.Error("an object was written despite the error")
	}
	if out, err := exec.Command(bin, "-c", "-o", obj, src).CombinedOutput(); err != nil {
		t.Errorf("default mode: %v\n%s", err, out)
	}
}

// TestStrictAsmIncludedStrings: a literal continued from an included file is one
// literal, and the position after it is right.
func TestStrictAsmIncludedStrings(t *testing.T) {
	path := "testdata/strict_asm/strings.c"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pp := newPreprocessor(nil, nil)
	pp.enableStrictAsm()
	src, err := pp.Preprocess(string(raw), path)
	if err != nil {
		t.Fatal(err)
	}
	l := newLexer(src, path)
	var v yySymType
	for tok := l.Lex(&v); tok != STRING_LIT; tok = l.Lex(&v) {
		if tok == 0 {
			t.Fatal("no string literal")
		}
	}
	if want := "abAC\a\b\x008"; v.sval != want {
		t.Errorf("got %q, want %q", v.sval, want)
	}
	if l.Lex(&v); l.file != path || l.line != 3 {
		t.Errorf("position %s:%d, want %s:3", l.file, l.line, path)
	}
}

// TestStrictAsmOperandsChecked: the operands of an accepted asm statement go
// through the semantic checks.
func TestStrictAsmOperandsChecked(t *testing.T) {
	unit := muslUnit{src: "testdata/strict_asm/empty_template_bad.c"}
	class := compileUnit(unit, sweepOptions{strictAsm: true}, "")
	if !strings.Contains(class, "semcheck") {
		t.Errorf("got %q, want a semcheck failure", class)
	}
}
