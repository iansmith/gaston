package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestUniversalCharacterNames: \uXXXX and \UXXXXXXXX in string literals of
// every element type, in character constants and in identifiers, where the
// name and the character itself are one spelling, also across files and in
// the preprocessor. The expected output is gcc's.
func TestUniversalCharacterNames(t *testing.T) {
	checkGccProgram(t, "testdata/universal_names.want", "testdata/universal_names.c", "testdata/universal_names_def.c")
}

// TestUniversalCharacterNameErrors: what C11 6.4.3 and gcc 13 refuse, in gcc's
// words.
func TestUniversalCharacterNameErrors(t *testing.T) {
	checkRejected(t, []rejectedProgram{
		// Not below 00A0 but for $, @ and `; no surrogate; nothing from 80000000.
		{`char *s = "\u0041";`, `\u0041 is not a valid universal character`},
		{`char *s = "\u0000";`, `\u0000 is not a valid universal character`},
		{`char *s = "\u009f";`, `\u009f is not a valid universal character`},
		{`char *s = "\u00A0\u009F";`, `\u009F is not a valid universal character`},
		{`char *s = "\ud800";`, `\ud800 is not a valid universal character`},
		{`char *s = "\U0000dfff";`, `\U0000dfff is not a valid universal character`},
		{`char *s = "\U80000000";`, `\U80000000 is not a valid universal character`},
		{`char *s = "\UFFFFFFFF";`, `\UFFFFFFFF is not a valid universal character`},
		{`int c = '\u0020';`, `\u0020 is not a valid universal character`},
		{`int c = L'\ud800';`, `\ud800 is not a valid universal character`},
		// Four digits, or eight.
		{`char *s = "\u12";`, `incomplete universal character name \u12`},
		{`char *s = "\U0001F60";`, `incomplete universal character name \U0001F60`},
		{`char *s = "\u";`, `incomplete universal character name \u`},
		{`int c = '\u00e';`, `incomplete universal character name \u00e`},
		// UTF-16 has nothing above U+10FFFF.
		{`unsigned short *s = u"\U00110000";`, "converting UCN to execution character set"},
		{`int c = '';`, "empty character constant"},
		{`int c = L'';`, "empty character constant"},
		// In #if, which the preprocessor evaluates.
		{"#if '\\u0041'\n#endif\nint x;", `\u0041 is not a valid universal character`},
		{"#if L'\\ud800'\n#endif\nint x;", `\ud800 is not a valid universal character`},
		{"#if '\\u12'\n#endif\nint x;", `incomplete universal character name \u12`},
		{"#if u'\\U00110000'\n#endif\nint x;", "converting UCN to execution character set"},
		// Identifiers.
		{`int \u0041 = 1;`, `\u0041 is not a valid universal character`},
		{`int a\ud800 = 1;`, `\ud800 is not a valid universal character`},
		{`int a = 1; int f(void) { return a\u0020; }`, `\u0020 is not a valid universal character`},
		{`int a\u00d7 = 1;`, `universal character \u00d7 is not valid in an identifier`},
		{`int a\u0040 = 1;`, `universal character \u0040 is not valid in an identifier`},
		{`int a\u0060 = 1;`, `universal character \u0060 is not valid in an identifier`},
		{`int \u0300a = 1;`, `universal character \u0300 is not valid at the start of an identifier`},
		{"int \u0300a = 1;", `universal character \u0300 is not valid at the start of an identifier`},
		{"int a\u00d7 = 1;", `stray '\303' in program`},
		{"int a\xff = 1;", `stray '\377' in program`},
		{`int a\u12 = 1;`, "syntax error"},
		{`int x = 1\u00e9;`, "syntax error"},
	})
	checkAccepted(t, []string{
		`char *s = "\u0024\u0040\u0060";`,
		`char *s = "\U0010FFFF\U00110000\U7FFFFFFF";`, // a warning from 110000
		`unsigned *s = U"\U00110000", *w = L"\U7FFFFFFF";`,
		`int c = '\u00e9' + 'ab' + 'abcde' + L'ab';`, // warnings
		`int \u0024, a\u0024b, \u00e9, a\u0300, \U0001F600, \u00a8, \ufffd, \U000EFFFD;`,
		"int \u00e9, a\u0300b, \U0001F600, $, a$;",
		`#if 0` + "\n" + `int \u0041 = "\u0041" '\u12';` + "\n#endif\n",
	})
	// "outside the UCS codespace" is an error under -pedantic-errors.
	pedanticErrors = true
	defer func() { pedanticErrors = false }()
	checkRejected(t, []rejectedProgram{
		{`char *s = "\U00110000";`, `\U00110000 is outside the UCS codespace`},
		{"#if '\\U00110000'\n#endif\nint x;", `\U00110000 is outside the UCS codespace`},
	})
}

// TestIdentifierCharacters: which characters an identifier may have, and may
// start with, are gcc 13's (C11 annex D): each end of every range, the
// characters next to it, and the rest of what 6.4.3 excludes.
func TestIdentifierCharacters(t *testing.T) {
	requireInterop(t)
	var points []rune
	for _, ranges := range [][][2]rune{identRanges, identNotFirst} {
		for _, r := range ranges {
			points = append(points, r[0]-1, r[0], r[0]+1, r[1]-1, r[1], r[1]+1)
		}
	}
	points = append(points, 0x24, 0x40, 0x60, 0xa0, 0xd7ff, 0xe000, 0xfffe, 0xffff, 0xeffff, 0xf0000, 0x10fffd, 0x10ffff, 0x110000)
	slices.Sort(points)
	points = slices.Compact(points)
	dir := t.TempDir()
	// refused lists the lines that a compiler's messages name.
	refused := func(out string) string {
		var lines []int
		for _, m := range regexp.MustCompile(`(?m)^[^:\n]*t\.c:(\d+):`).FindAllStringSubmatch(out, -1) {
			n, _ := strconv.Atoi(m[1])
			lines = append(lines, n)
		}
		slices.Sort(lines)
		return fmt.Sprint(slices.Compact(lines))
	}
	for _, form := range []string{"int a%d%s;", "int %[2]s%[1]d;"} {
		var src strings.Builder
		for i, r := range points {
			name := fmt.Sprintf(`\U%08x`, r)
			if r >= 0xd800 && r <= 0xdfff {
				name = `\u00c0` // a surrogate is not a character; the line stays for the numbering
			}
			fmt.Fprintf(&src, form+"\n", i, name)
		}
		file := filepath.Join(dir, "t.c")
		if err := os.WriteFile(file, []byte(src.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		gcc, _ := exec.Command("gcc", "-std=gnu17", "-fsyntax-only", "-fmax-errors=0", "-w", file).CombinedOutput()
		want, got := refused(string(gcc)), refused(compileDiags(t, src.String()))
		if want == "[]" {
			t.Errorf("%s: gcc refuses nothing:\n%s", form, gcc)
		}
		if got != want {
			t.Errorf("%s: refused lines differ (line n+1 is %s)\ngot  %s\nwant %s", form, "points[n]", got, want)
		}
	}
}

// TestAppendUTF8: the UTF-8 of a value above U+10FFFF is gcc's, of four to six
// bytes.
func TestAppendUTF8(t *testing.T) {
	for _, tt := range []struct {
		v    uint32
		want string
	}{
		{0x24, "24"}, {0x7f, "7f"}, {0x80, "c280"}, {0xe9, "c3a9"}, {0x7ff, "dfbf"}, {0x800, "e0a080"}, {0x2126, "e284a6"},
		{0xffff, "efbfbf"}, {0x10000, "f0908080"}, {0x1f600, "f09f9880"}, {0x10ffff, "f48fbfbf"},
		{0x110000, "f4908080"}, {0x1fffff, "f7bfbfbf"}, {0x200000, "f888808080"}, {0x3ffffff, "fbbfbfbfbf"},
		{0x4000000, "fc8480808080"}, {0x7fffffff, "fdbfbfbfbfbf"},
	} {
		if got := fmt.Sprintf("%x", appendUTF8(nil, tt.v)); got != tt.want {
			t.Errorf("%#x: got %s, want %s", tt.v, got, tt.want)
		}
	}
}
