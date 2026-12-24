package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// saidRow is a file compiled with opts and what gcc 13 and gaston say of it,
// "line: text". fails: the file is refused.
type saidRow struct {
	file, opts string
	want       []string
	fails      bool
}

// checkSaid compiles each row's file of dir with gaston, and with gcc if that
// is asked for, and compares what they say with the row, but for syntax errors
// and what they lead to: ignore names the messages that do not count.
func checkSaid(t *testing.T, dir string, rows []saidRow, ignore ...string) {
	t.Helper()
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range rows {
		for _, cc := range compilers {
			r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-isystem", "sys", "-c", "-o", os.DevNull, tt.file)...)
			var got []string
			for _, line := range saidOf(r.stderr) {
				line, own := strings.CutPrefix(line, tt.file+":")
				if own && !slices.ContainsFunc(ignore, func(s string) bool { return strings.Contains(line, s) }) {
					got = append(got, strings.Replace(line, "#if: ", "", 1))
				}
			}
			if !slices.Equal(got, tt.want) || (r.status != 0) != tt.fails {
				t.Errorf("%s %s %s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), tt.file, tt.opts, r.status,
					strings.Join(got, "\n\t"), strings.Join(tt.want, "\n\t"))
			}
		}
	}
}

// TestIdentifierOptions: what an identifier may have in the C90 modes and with
// -fno-dollars-in-identifiers, and the characters that no token has. gaston
// took \u00e9 in the identifiers of C90 and warned of nothing, had no such
// option, and took a null character for the end of the file.
func TestIdentifierOptions(t *testing.T) {
	dir := tree(t, map[string]string{
		"ucn.c":    "int a\\u00e9 = 1;\n",
		"utf.c":    "int \u00e9 = 2;\n",
		"str.c":    "#include <us.h>\nconst char *s = \"\\u00e9\" US;\n#if L'\\u00e9' == 0xe9\nint c = L'\\u00e9';\n#endif\n#if 0\n\"\\u00e9\"\n#endif\n#define S(x) #x\nconst char *u = S(\\u00e9), *v = \"\u00e9\";\n",
		"dol.c":    "#if 0\nint a$b;\n#endif\n#define S(x) #x\nconst char *s = S(1$2 $);\nint a$b, $c;\n",
		"dolsys.c": "#include <do.h>\nint a$b;\n",
		"dol1.c":   "int a$b;\n",
		"dolucn.c": "int \\u0024c;\n",
		"dolop.c":  "_Pragma(\"foo a$b\")\nint c$;\n",
		"dolif.c":  "#if $a\n#endif\n",
		"stray.c":  "int a = 1 @;\nint b = 2 `;\nint c # = 3;\nint d\\ = 4;\nint e = 5 \x01;\n",
		"nul.c":    "int a = 1\x00\x00 + 2;\nint b\x00;\n",
		"nulend.c": "int a;\n\x00 this is no C (\n",
		"sys/us.h": "#define US \"\\u00e9\"\nstatic const char *us = \"\\u00e9\";\n",
		"sys/do.h": "int sys$d;\n",
	})
	const (
		strayBack = `stray '\' in program`
		dollar    = "stray '$' in program"
		null      = "null character(s) ignored"
	)
	checkSaid(t, dir, []saidRow{
		{"ucn.c", "", nil, false},
		{"ucn.c", "-std=c99 -pedantic-errors", nil, false},
		{"ucn.c", "-std=c89", []string{"1: " + strayBack}, true},
		{"ucn.c", "-std=gnu89 -w", []string{"1: " + strayBack}, true},
		{"utf.c", "-std=c99", nil, false},
		{"utf.c", "-std=gnu89", []string{`1: stray '\303' in program`}, true},
		{"str.c", "-std=c99 -pedantic-errors", nil, false},
		{"str.c", "-std=c89 -w", nil, false},
		{"dol.c", "-std=c89", nil, false},
		{"dol.c", "-std=c89 -pedantic", []string{"5: " + dollarC90}, false},
		{"dolop.c", "-std=c89", nil, false},
		{"dolop.c", "-std=c89 -pedantic", []string{"1: " + dollarC90}, false},
		{"dol.c", "-std=gnu89 -pedantic-errors", []string{"5: " + dollarC90}, true},
		{"dol.c", "-std=c99 -pedantic-errors", nil, false},
		{"dol.c", "-std=c89 -pedantic -Werror=pedantic", []string{"5: " + dollarC90}, false},
		{"dol.c", "-std=c89 -pedantic -Werror", []string{"5: " + dollarC90}, true},
		{"dol.c", "-std=c89 -pedantic -Wno-pedantic", nil, false},
		{"dol.c", "-std=c89 -pedantic -fdollars-in-identifiers", []string{"5: " + dollarC90}, false},
		{"dolsys.c", "-std=c89 -pedantic", nil, false},
		{"dol1.c", "-fno-dollars-in-identifiers", []string{"1: " + dollar}, true},
		{"dol1.c", "-fno-dollars-in-identifiers -fdollars-in-identifiers", nil, false},
		{"dolucn.c", "", nil, false},
		{"dolucn.c", "-fno-dollars-in-identifiers", []string{`1: universal character \u0024 is not valid in an identifier`}, true},
		{"dolif.c", "-fno-dollars-in-identifiers", []string{`1: token "$" is not valid in preprocessor expressions`}, true},
		{"stray.c", "", []string{"1: stray '@' in program", "2: stray '`' in program", "3: stray '#' in program", "4: " + strayBack, `5: stray '\1' in program`}, true},
		{"nul.c", "", []string{"1: " + null, "2: " + null}, false},
		{"nul.c", "-Werror", []string{"1: " + null, "2: " + null}, true},
		{"nul.c", "-w", nil, false},
		{"nulend.c", "", []string{"2: " + null}, true},
	}, "expected", "syntax error", "undeclared", "has a body", "unknown type")
	for _, std := range []string{"-std=c89", "-std=gnu89 -pedantic-errors"} {
		compilers := []string{driverBin(t)}
		if checkGcc() {
			compilers = append(compilers, "gcc")
		}
		want := []string{"str.c:10: " + ucnNotC90, "str.c:2: " + ucnNotC90, "str.c:2: " + ucnNotC90, "str.c:3: " + ucnNotC90, "str.c:4: " + ucnNotC90}
		for _, cc := range compilers {
			r := runIn(t, dir, cc, append(strings.Fields(std), "-isystem", "sys", "-c", "-o", os.DevNull, "str.c")...)
			got := saidOf(r.stderr)
			slices.Sort(got) // gaston evaluates the #if before it compiles the rest
			got = slices.DeleteFunc(got, func(s string) bool { return !strings.Contains(s, ucnNotC90) })
			if !slices.Equal(got, want) || r.status != 0 {
				t.Errorf("%s %s str.c: status %d, said %q", filepath.Base(cc), std, r.status, got)
			}
		}
	}
}

// TestMacroNameSpace: "#define A+1" is a pedwarn of gcc 13 from C99 on and a
// warning in C90, where only "@" and "$" keep it a pedwarn. gaston said
// nothing.
func TestMacroNameSpace(t *testing.T) {
	dir := tree(t, map[string]string{
		"t.c": "#include <ws.h>\n#define A\"x\"\n#define B+1\n#define C/**/1\n#define D@\n#define E\n#define F()+1\n" +
			"#define G'a'\n#define H#x\n#if 0\n#define I+\n#endif\n#define J/* */\n#define K.5\nint i;\n",
		"plain.c":  "#define A+1\nint i;\n",
		"dol.c":    "#define A$ 1\nint i;\n",
		"sys/ws.h": "#define SW+1\n",
	})
	at := func(text string) (out []string) {
		for _, line := range []string{"2", "3", "5", "8", "9", "14"} {
			out = append(out, line+": "+text)
		}
		return out
	}
	checkSaid(t, dir, []saidRow{
		{"t.c", "", at(macroSpaceC99), false},
		{"t.c", "-std=c2x -pedantic-errors", at(macroSpaceC99), true},
		{"t.c", "-Werror", at(macroSpaceC99), true},
		{"t.c", "-w", nil, false},
		{"t.c", "-std=c89", at(macroSpaceC90), false},
		{"t.c", "-std=gnu89 -pedantic-errors", at(macroSpaceC90), true},
		{"plain.c", "-std=c89 -pedantic-errors", []string{"1: " + macroSpaceC90}, false},
		{"plain.c", "-DX=+1 -DY -std=c99", []string{"1: " + macroSpaceC99}, false},
		{"dol.c", "", nil, false},
		{"dol.c", "-fno-dollars-in-identifiers", []string{"1: " + macroSpaceC99}, false},
		{"dol.c", "-std=c89 -fno-dollars-in-identifiers -pedantic-errors", []string{"1: " + macroSpaceC90}, true},
	})
}

// TestNullsInLiterals: a null character in a literal stays there, and gcc 13
// warns of each such literal where it is written, though not in skipped lines
// or comments. gaston said nothing, and named an escape sequence of a character
// that cannot be shown by that character.
func TestNullsInLiterals(t *testing.T) {
	const (
		null    = "null character(s) preserved in literal"
		unknown = "unknown escape sequence: "
	)
	dir := tree(t, map[string]string{
		"skip.c":   "#if 0\nchar *p = \"a\x00b\";\n#endif\nint x; /* \"\x00\" */ // \"\x00\"\n",
		"use.c":    "#define A \"x\x00y\"\nchar *p = A;\nchar *q = A;\n#define S(x) #x\nchar *r = S(a\"b\x00c\");\n",
		"two.c":    "char *p = \"a\x00b\x00c\", *q = \"x\" \"y\x00\x00\";\nint c = '\x00';\n",
		"line.c":   "#pragma foo \"a\x00b\"\n#if '\x00'\n#endif\nint x;\n#line 9 \"line.c\\0\x00\"\n",
		"splice.c": "char *p = \"a\\\n\x00\";\nint after;\n",
		"esc.c":    "char *p = \"a\\\x00b\";\nchar *q = \"\\\x01 \\\x7f \\ \\\xc3\xa9 \\q\\~\";\n",
		"sys/n.h":  "static const char *n = \"\x00\";\n",
		"op.c":     "_Pragma(\"foo \\\"a\x00\\\"\")\nint x;\n#define P _Pragma(\"bar\")\nP P\n",
		"sys.c":    "#include <n.h>\nint x;\n",
		"val.c":    "char s[] = \"a\x00b\";\n_Static_assert(sizeof s == 4 && '\x00' == 0, \"size\");\n",
	})
	checkSaid(t, dir, []saidRow{
		{"skip.c", "", nil, false},
		{"use.c", "", []string{"1: " + null, "5: " + null}, false},
		{"use.c", "-std=c90 -pedantic-errors", []string{"1: " + null, "5: " + null}, false},
		{"use.c", "-w", nil, false},
		{"use.c", "-Werror", []string{"1: " + null, "5: " + null}, true},
		{"use.c", "-E", []string{"1: " + null, "5: " + null}, false},
		{"two.c", "", []string{"1: " + null, "1: " + null, "2: " + null}, false},
		{"line.c", "", []string{"1: " + null, "2: " + null, "5: " + null}, false},
		{"splice.c", "", []string{"1: " + null}, false},
		{"esc.c", "", []string{"1: " + unknown + `'\000'`, "2: " + unknown + `'\001'`, "2: " + unknown + `'\177'`,
			"2: " + unknown + `'\040'`, "2: " + unknown + `'\303'`, "2: " + unknown + `'\q'`, "2: " + unknown + `'\~'`}, false},
		{"op.c", "", []string{"1: " + null, "1: " + null}, false},
		{"op.c", "-std=c89", []string{"1: " + null, "1: " + null}, false},
		{"sys.c", "", nil, false},
		{"val.c", "", []string{"1: " + null, "2: " + null}, false},
	})
}
