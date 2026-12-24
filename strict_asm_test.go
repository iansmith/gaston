package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// parseAsm preprocesses and parses testdata/strict_asm/<name>.c and returns
// the diagnostics as "file:line: message", without the source context.
func parseAsm(t *testing.T, name string) []string {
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
	pp.lineMarkers = true
	src, ppErr := pp.Preprocess(string(raw), path)
	lex := newLexer(src, path)
	yyParse(lex)
	w.Close()
	out, _ := io.ReadAll(r)
	if ppErr != nil {
		t.Fatal(ppErr)
	}

	var diags []string
	context := regexp.MustCompile(` \[before: .*`)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.Contains(line, ": note: ") && len(diags) > 0 {
			diags[len(diags)-1] += "\n" + line
		} else if line != "" {
			diags = append(diags, context.ReplaceAllString(line, ""))
		}
	}
	errors := 0
	for _, d := range diags {
		if !strings.Contains(d, ": warning: ") {
			errors++
		}
	}
	if errors != lex.errors {
		t.Errorf("%d diagnostics but %d errors counted", errors, lex.errors)
	}
	return diags
}

// TestStrictAsm: every asm construct that is not implemented is reported once,
// at its own file and line, and nothing else is.
func TestStrictAsm(t *testing.T) {
	const (
		dir      = "testdata/strict_asm/"
		inline   = "inline asm is not supported"
		brk      = ": unknown instruction 'brk' (line 1, column 1 of the template)"
		register = "register variable bound with __asm__ is not supported"
	)
	for _, tt := range []struct {
		name string
		want []string
	}{
		{"ok", nil},
		{"statement", []string{dir + "statement.c:6: " + inline + ": unexpected '(' (line 1, column 20 of the template)",
			dir + "statement.c:10: " + inline + brk, dir + "statement.c:11: " + inline + brk}},
		{"header", []string{dir + "in_header.h:1: " + inline + brk + "\n" + dir + "in_header.h:6: note: in expansion of macro 'NOP'",
			dir + "header.c:3: " + inline + " at file scope"}},
		{"file_scope", []string{dir + "file_scope.c:1: " + inline + " at file scope"}},
		{"empty_template", nil},
		{"empty_template_out", []string{
			dir + `empty_template_out.c:4: asm input constraint "1" matches no write-only output operand`,
			dir + `empty_template_out.c:4: inline asm with an empty template leaves output operand "=r" undefined`,
			dir + `empty_template_out.c:5: inline asm with an empty template leaves output operand "=&r" undefined`,
			dir + `empty_template_out.c:6: asm output operand is not an lvalue`,
			dir + `empty_template_out.c:7: asm input operand has output constraint "=r"`,
			dir + `empty_template_out.c:8: asm input constraint "[z]" matches no write-only output operand`,
			dir + `empty_template_out.c:8: inline asm with an empty template leaves output operand "=r" undefined`,
			dir + `empty_template_out.c:9: asm input constraint "0" matches no write-only output operand`,
			dir + `empty_template_out.c:10: asm output operand 0 is matched by two inputs`,
			dir + `empty_template_out.c:11: asm goto is not supported`}},
		{"bare", []string{dir + "bare.c:3: " + inline}},
		{"register_var", []string{dir + "register_var.c:3: " + register, dir + "register_var.c:4: " + register}},
		{"label", []string{
			// gcc ignores the label of an automatic variable, with this warning.
			// The label of the static variable in line 4 names its symbol and
			// the one of the typedef in line 10 names nothing: gcc says
			// nothing of either, and neither is an error here any more.
			dir + "label.c:3: warning: ignoring 'asm' specifier for non-static local variable 'x'",
			dir + "label.c:8: 'g' has two different asm labels",
			dir + "label.c:9: asm label of 'h' is empty"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := parseAsm(t, tt.name)
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

// TestStrictAsmCommand: no compile discards asm, whatever the switches.
func TestStrictAsmCommand(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "gaston")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	src, obj := "testdata/strict_asm/header.c", filepath.Join(dir, "h.o")
	for _, args := range [][]string{
		{"-c", "-o", obj, src},
		{"-o", filepath.Join(dir, "h"), src},
		{"-musl", "-nostartfiles", "-o", filepath.Join(dir, "h"), src},
	} {
		out, err := exec.Command(bin, args...).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "testdata/strict_asm/in_header.h:6: ") {
			t.Errorf("%v: err %v, output:\n%s", args, err, out)
		}
	}
	if _, err := os.Stat(obj); err == nil {
		t.Error("an object was written despite the error")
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
	pp.lineMarkers = true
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
	class := compileUnit(unit, sweepOptions{}, "")
	if !strings.Contains(class, "semcheck") {
		t.Errorf("got %q, want a semcheck failure", class)
	}
}

// TestAsmLabelSymbols: the symbol table has the names that asm labels give, with
// the binding and visibility of the declarations, as gcc's does.
func TestAsmLabelSymbols(t *testing.T) {
	const src = "testdata/strict_asm/label_symbols.c"
	want := []string{
		"alias_symbol STB_WEAK STV_DEFAULT defined",
		"array_symbol STB_GLOBAL STV_DEFAULT defined",
		"called_symbol STB_GLOBAL STV_DEFAULT undefined",
		"common_symbol STB_GLOBAL STV_DEFAULT defined",
		"data_symbol STB_GLOBAL STV_DEFAULT defined",
		"extern_symbol STB_GLOBAL STV_DEFAULT undefined",
		"func_symbol STB_GLOBAL STV_DEFAULT defined",
		"hidden_symbol STB_GLOBAL STV_HIDDEN defined",
		"in_block_symbol STB_GLOBAL STV_DEFAULT undefined",
		"in_table_symbol STB_GLOBAL STV_DEFAULT undefined",
		"plain STB_GLOBAL STV_DEFAULT defined",
		"swap_a STB_GLOBAL STV_DEFAULT defined",
		"swap_b STB_WEAK STV_DEFAULT defined",
		"table STB_GLOBAL STV_DEFAULT defined",
		"weak_def_symbol STB_WEAK STV_DEFAULT defined",
		"weak_undef_symbol STB_WEAK STV_DEFAULT undefined",
	}
	dir := t.TempDir()
	obj := filepath.Join(dir, "gaston.o")
	if err := compileObjPath(src, obj, nil); err != nil {
		t.Fatal(err)
	}
	if got := symbolAttrs(t, obj); !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if gcc, err := exec.LookPath("gcc"); err == nil {
		ref := filepath.Join(dir, "gcc.o")
		if out, err := exec.Command(gcc, "-w", "-O0", "-c", "-o", ref, src).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
		if got := symbolAttrs(t, ref); !slices.Equal(got, want) {
			t.Errorf("gcc disagrees with the reference list:\n%s", strings.Join(got, "\n"))
		}
	}
}
