package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// pragmaCompilers are gaston and, if asked for, gcc.
func pragmaCompilers(t *testing.T) []string {
	if checkGcc() {
		return []string{driverBin(t), "gcc"}
	}
	return []string{driverBin(t)}
}

// symbolsOf compiles src with cc and returns the symbols of the object as nm
// names them, "name:T", sorted, without those that mark code and data.
func symbolsOf(t *testing.T, cc, src string) string {
	t.Helper()
	dir := tree(t, map[string]string{"t.c": src})
	if r := runIn(t, dir, cc, "-w", "-c", "-o", "t.o", "t.c"); r.status != 0 {
		t.Fatalf("%s: %s\n%s", filepath.Base(cc), src, r.stderr)
	}
	var syms []string
	for _, line := range strings.Split(runIn(t, dir, "nm", "t.o").stdout, "\n") {
		if f := strings.Fields(line); len(f) >= 2 && !strings.HasPrefix(f[len(f)-1], "$") {
			syms = append(syms, f[len(f)-1]+":"+f[len(f)-2])
		}
	}
	slices.Sort(syms)
	return strings.Join(syms, " ")
}

// TestPragmaSymbols: "#pragma weak" and "#pragma redefine_extname" give the
// object the symbols that gcc 13's object has.
func TestPragmaSymbols(t *testing.T) {
	if _, err := exec.LookPath("nm"); err != nil {
		t.Skip("no nm")
	}
	for _, tt := range []struct{ src, want string }{
		// weak, for a declaration after the pragma and before it
		{"#pragma weak f\n#pragma weak v\n#pragma weak never\nint f(void) { return 1; }\nint v = 2;\n", "f:W v:V"},
		{"int f(void) { return 1; }\nint v = 2;\nint z;\n#pragma weak f\n#pragma weak v\n#pragma weak z\n", "f:W v:V z:V"},
		{"extern int f(void);\nextern int v;\n#pragma weak f\n#pragma weak v\nint use(void) { return f ? f() + v : 0; }\n", "f:w use:T v:w"},
		{"#pragma weak f\nint use(void) { extern int f(void); return f ? f() : 0; }\n", "f:w use:T"},
		{"int use(void) {\n#pragma weak f\n\treturn 0;\n}\nint f(void) { return 1; }\n", "f:W use:T"},
		// no macro is expanded
		{"#define M f\n#pragma weak M\nint M(void) { return 1; }\n", "f:T"},
		// a local variable is not the symbol
		{"int use(void) { int f = 1;\n#pragma weak f\n\treturn f; }\nint f(void) { return 1; }\n", "f:W use:T"},
		// aliases: not declared, declared after, declared before
		{"#pragma weak a = f\n#pragma weak b = v\nint f(void) { return 1; }\nint v = 2;\n", "a:W b:V f:T v:D"},
		{"int f(void) { return 1; }\n#pragma weak a = f\nextern int a(void);\nint use(void) { return a(); }\n", "a:W f:T use:T"},
		{"int f(void) { return 1; }\nextern int a(void);\n#pragma weak a = f\n", "a:W f:T"},
		{"#pragma weak a = f junk\nint f(void) { return 1; }\n", "a:W f:T"},
		// redefine_extname, for a declaration after the pragma
		{"#pragma redefine_extname f g\n#pragma redefine_extname v w\nextern int f(void);\nextern int v;\nint use(void) { return f() + v; }\n", "g:U use:T w:U"},
		{"#pragma redefine_extname v w\n#pragma redefine_extname z y\nint v = 2;\nint z;\n", "w:D y:B"},
		{"#pragma redefine_extname f g\nextern int f(void);\nint f(void) { return 1; }\n", "g:T"},
		{"#pragma redefine_extname f g\nint use(void) { extern int f(void); return f(); }\n", "g:U use:T"},
		// the definition of a function is not such a declaration, and a static one neither
		{"#pragma redefine_extname f g\nint f(void) { return 1; }\n", "f:T"},
		{"#pragma redefine_extname f g\nstatic int f(void) { return 1; }\nint use(void) { return f(); }\n", "f:t use:T"},
		// and for what is declared before it, used or defined
		{"extern int f(void);\nextern int v;\nint use(void) { return f(); }\n#pragma redefine_extname f g\n#pragma redefine_extname v w\nint more(void) { return f() + v; }\n", "g:U more:T use:T w:U"},
		{"extern int f(void);\nint z;\nint use(void) { return f() + z; }\n#pragma redefine_extname f g\n#pragma redefine_extname z y\n", "g:U use:T y:B"},
		// but not for what is defined by then. (One pragma to a file here: after
		// a pragma that it ignores, gcc 13 renames a defined object.)
		{"int f(void) { return 1; }\n#pragma redefine_extname f g\n", "f:T"},
		{"int v = 2;\n#pragma redefine_extname v w\n", "v:D"},
		// a static declaration after "#pragma weak" is not what the pragma is for
		{"#pragma weak f\nstatic int f(void) { return 1; }\nint use(void) { return f(); }\n", "f:t use:T"},
		// macros are expanded
		{"#define OLD f\n#define NEW g\n#pragma redefine_extname OLD NEW\nextern int f(void);\nint use(void) { return f(); }\n", "g:U use:T"},
		// an asm label and an earlier pragma go before
		{"extern int f(void) __asm__(\"a\");\n#pragma redefine_extname f g\nint use(void) { return f(); }\n", "a:U use:T"},
		{"#pragma redefine_extname f g\nextern int f(void) __asm__(\"a\");\nint use(void) { return f(); }\n", "a:U use:T"},
		{"#pragma redefine_extname f g\n#pragma redefine_extname f h\nextern int f(void);\nint use(void) { return f(); }\n", "g:U use:T"},
	} {
		for _, cc := range pragmaCompilers(t) {
			if got := symbolsOf(t, cc, tt.src); got != tt.want {
				t.Errorf("%s: %s\n\tgot  %s\n\twant %s", filepath.Base(cc), tt.src, got, tt.want)
			}
		}
	}
}

// TestPragmaSymbolsPreprocessed: -E leaves the pragmas to the compiler, with
// the macros expanded where the pragma expands them, so that what it writes
// compiles to the same symbols.
func TestPragmaSymbolsPreprocessed(t *testing.T) {
	if _, err := exec.LookPath("nm"); err != nil {
		t.Skip("no nm")
	}
	const src = "#define OLD f\n#define NEW g\n#pragma redefine_extname OLD NEW\nextern int f(void);\n" +
		"#pragma weak a = use\n#pragma weak OLD\nint use(void) { return f(); }\n#pragma message(\"kept\")\n"
	const want = "a:W g:U use:T"
	dir := tree(t, map[string]string{"t.c": src})
	for _, cc := range pragmaCompilers(t) {
		r := runIn(t, dir, cc, "-E", "t.c")
		if r.status != 0 || r.stderr != "" || !strings.Contains(r.stdout, "#pragma message(\"kept\")") {
			t.Fatalf("%s -E: status %d:\n%s%s", filepath.Base(cc), r.status, r.stdout, r.stderr)
		}
		for _, text := range []string{src, r.stdout} {
			if got := symbolsOf(t, cc, text); got != want {
				t.Errorf("%s: %s\n\tgot  %s\n\twant %s", filepath.Base(cc), text, got, want)
			}
		}
	}
}

// TestPragmaSymbolDiagnostics: what gcc 13 says of the two pragmas, as
// "line: text"; fails is the error of what it rejects.
func TestPragmaSymbolDiagnostics(t *testing.T) {
	for _, tt := range []struct {
		src   string
		want  []string
		fails string
	}{
		{"#pragma weak f\n#pragma weak a = f\n#pragma redefine_extname v w\nint f(void) { return 1; }\nextern int v;\n", nil, ""},
		{"#pragma weak\nint x;", []string{"1: malformed '#pragma weak', ignored"}, ""},
		{"#pragma weak 1\nint x;", []string{"1: malformed '#pragma weak', ignored"}, ""},
		{"#pragma weak a =\nint x;", []string{"1: malformed '#pragma weak', ignored"}, ""},
		{"#pragma weak a = 1\nint x;", []string{"1: malformed '#pragma weak', ignored"}, ""},
		{"#pragma weak x y\nint x;", []string{"1: junk at end of '#pragma weak'"}, ""},
		{"int f(void) { return 1; }\n#pragma weak a = f g\n", []string{"2: junk at end of '#pragma weak'"}, ""},
		{"typedef int T;\n#pragma weak T\nint x;", []string{"1: '#pragma weak' declaration of 'T' not allowed, ignored"}, ""},
		{"#pragma weak T\ntypedef int T;\nstruct s { int m; };\n#pragma weak s\nint x;", nil, ""},
		{"#pragma redefine_extname\nint x;", []string{"1: malformed '#pragma redefine_extname', ignored"}, ""},
		{"#pragma redefine_extname a\nint x;", []string{"1: malformed '#pragma redefine_extname', ignored"}, ""},
		{"#pragma redefine_extname 1 2\nint x;", []string{"1: malformed '#pragma redefine_extname', ignored"}, ""},
		{"#pragma redefine_extname a b c\nint x;", []string{"1: junk at end of '#pragma redefine_extname'"}, ""},
		{"extern int f(void) __asm__(\"a\");\n#pragma redefine_extname f g\n", []string{"2: '#pragma redefine_extname' ignored due to conflict with previous rename"}, ""},
		{"#pragma redefine_extname f g\nextern int f(void) __asm__(\"a\");\n", []string{"2: '#pragma redefine_extname' ignored due to conflict with 'asm' declaration"}, ""},
		{"#pragma redefine_extname f g\n#pragma redefine_extname f h\nint x;", []string{"2: '#pragma redefine_extname' ignored due to conflict with previous '#pragma redefine_extname'"}, ""},
		{"#pragma redefine_extname f g\n#pragma redefine_extname f g\nextern int f(void) __asm__(\"g\");\n", nil, ""},
		{"int f(void) { return 1; }\n#pragma redefine_extname f g\n", []string{"2: '#pragma redefine_extname' ignored due to conflict with previous rename"}, ""},
		{"int v = 1;\n#pragma redefine_extname v w\n", []string{"2: '#pragma redefine_extname' ignored due to conflict with previous rename"}, ""},
		{"#pragma weak f\nstatic int f(void) { return 1; }\nint use(void) { return f(); }\n", nil, ""},
		// errors
		{"static int f(void) { return 1; }\n#pragma weak f\nint use(void) { return f(); }\n", nil, "weak declaration of 'f' must be public"},
		{"static int v;\n#pragma weak v\nint use(void) { return v; }\n", nil, "weak declaration of 'v' must be public"},
		{"#pragma weak a = nowhere\nint x;", nil, "'a' aliased to undefined symbol 'nowhere'"},
		{"extern int f(void);\n#pragma weak a = f\n", nil, "'a' aliased to undefined symbol 'f'"},
		{"#pragma weak a = a\nint x;", nil, "'a' aliased to undefined symbol 'a'"},
		{"int f(void) { return 1; }\nint a(void) { return 2; }\n#pragma weak a = f\n", nil, "'a' defined both normally and as 'alias' attribute"},
	} {
		dir := tree(t, map[string]string{"t.c": tt.src + "\n"})
		for _, cc := range pragmaCompilers(t) {
			name := filepath.Base(cc) + ": " + tt.src
			if tt.fails != "" {
				if r := runIn(t, dir, cc, "-c", "-o", os.DevNull, "t.c"); r.status == 0 || !strings.Contains(r.stderr, tt.fails) {
					t.Errorf("%s\n\tstatus %d, want an error with %q:\n%s", name, r.status, tt.fails, r.stderr)
				}
				continue
			}
			for _, mode := range []struct {
				opt           string
				silent, fails bool
			}{
				{"", false, false},
				{"-pedantic-errors", false, false},
				{"-Werror", false, len(tt.want) > 0},
				{"-Wno-pragmas", true, false},
				{"-Werror -Wno-error=pragmas", false, false},
				{"-w", true, false},
			} {
				status, got := inlineSaid(t, dir, cc, "t.c", strings.Fields(mode.opt)...)
				want := tt.want
				if mode.silent {
					want = nil
				}
				if !slices.Equal(got, want) || (status != 0) != mode.fails {
					t.Errorf("%s [%s]: status %d, said\n\t%s\nwant\n\t%s", name, mode.opt, status, strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
				}
			}
		}
	}
}

// TestPragmaMessage: "#pragma message" gives gcc 13's note, whatever the
// options are, and its warnings for what is no message.
func TestPragmaMessage(t *testing.T) {
	const src = `#pragma message("hello")
#pragma message "two " "parts"
#define TXT "from a macro"
#pragma message(TXT)
#pragma message TXT " and more"
#pragma message
#pragma message(
#pragma message("x") junk
#pragma message(1)
#pragma message L"wide"
#pragma message("tab\there \x41 %s \"quoted\" \\")
_Pragma("message(\"by the operator\")")
#define STR(x) #x
#define XSTR(x) STR(x)
#pragma message("line " XSTR(__LINE__) " of " __FILE__)
#pragma message("open"
#pragma message("x" 1)
#pragma message ("y") ("z")
#if 0
#pragma message("skipped")
#endif
#include <m.h>
int x;
void f(void) {
#pragma message("in a function")
}
`
	notes := []string{
		"1: note: '#pragma message: hello'",
		"2: note: '#pragma message: two parts'",
		"4: note: '#pragma message: from a macro'",
		"5: note: '#pragma message: from a macro and more'",
		"8: note: '#pragma message: x'",
		"11: note: '#pragma message: tab\there A %s \"quoted\" \\'",
		"12: note: '#pragma message: by the operator'",
		"15: note: '#pragma message: line 15 of t.c'",
		"18: note: '#pragma message: y'",
		"25: note: '#pragma message: in a function'",
	}
	warnings := []string{
		"6: expected a string after '#pragma message'",
		"7: expected a string after '#pragma message'",
		"8: junk at end of '#pragma message'",
		"9: expected a string after '#pragma message'",
		"10: expected a string after '#pragma message'",
		"16: malformed '#pragma message', ignored",
		"17: malformed '#pragma message', ignored",
		"18: junk at end of '#pragma message'",
	}
	dir := tree(t, map[string]string{"t.c": src, "sys/m.h": "#pragma message(\"of a system header\")\n#pragma message\n"})
	for _, cc := range pragmaCompilers(t) {
		for _, mode := range []struct {
			opt            string
			warns, fails   bool
			preprocessOnly bool
		}{
			{"", true, false, false},
			{"-pedantic-errors", true, false, false},
			{"-w", false, false, false},
			{"-Wno-pragmas", false, false, false},
			{"-Werror", true, true, false},
			{"-E", false, false, true},
		} {
			opts := append([]string{"-isystem", "sys"}, strings.Fields(mode.opt)...)
			r := runIn(t, dir, cc, append(opts, "-c", "-o", os.DevNull, "t.c")...)
			status, got := inlineSaid(t, dir, cc, "t.c", opts...)
			want := slices.Clone(notes)
			if mode.warns {
				want = append(want, warnings...)
			}
			if mode.preprocessOnly {
				want = nil
			}
			slices.Sort(want)
			if !slices.Equal(got, want) || (status != 0) != mode.fails {
				t.Errorf("%s [%s]: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), mode.opt, status, strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
			}
			// The system header's note is given, and its warning is not.
			if header := strings.Count(r.stderr, "m.h:1: note: '#pragma message: of a system header'") + strings.Count(r.stderr, "m.h:1:9: note: '#pragma message: of a system header'"); (header == 1) == mode.preprocessOnly || strings.Contains(r.stderr, "m.h:2") {
				t.Errorf("%s [%s]: of the system header:\n%s", filepath.Base(cc), mode.opt, r.stderr)
			}
		}
		// A wide string is an error.
		wide := tree(t, map[string]string{"t.c": "#pragma message(\"a\" L\"b\")\nint x;\n"})
		if r := runIn(t, wide, cc, "-c", "-o", os.DevNull, "t.c"); r.status == 0 || !strings.Contains(r.stderr, "a wide string is invalid in this context") {
			t.Errorf("%s: a wide string: status %d:\n%s", filepath.Base(cc), r.status, r.stderr)
		}
	}
}
