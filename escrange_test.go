package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestEscapeRange: gcc 13 reports a numeric escape sequence that an element of
// its literal does not hold, by default, at the token after a string and at a
// character constant; -pedantic-errors makes it an error. "\x" without a digit
// is an error. gaston took both without a word.
func TestEscapeRange(t *testing.T) {
	const (
		hex   = "hex escape sequence out of range"
		octal = "octal escape sequence out of range"
		multi = "multi-character character constant"
	)
	src := strings.Join([]string{
		`#include <q.h>`,
		`const char *a = "x"`,
		`  "\x100"`,
		`  "y" "\400";`, // both
		`const void *b = "\x100" L"a" L"\x1ffffffff";`,
		`const void *c = "\x10000" u"\x100"`,
		`   "\x1ffff"`,
		`  ;`, // both
		`const char *d = SQ;`,
		`#define Q "\x100"`,
		`const char *e =`,
		`  Q`,
		`  "\q\x100";`, // three
		`int f = '\400' + '\x1\x100';`,
		`int g = L'\x100' + u'\x10000' + U'\x1ffffffff' + L'\377';`,
		`const char *h = "\xff\377\x00000000041", *i = "\777";`,
		`#if 0`,
		`int j = '\x100';`,
		`#endif`,
	}, "\n") + "\n"
	dir := tree(t, map[string]string{
		"t.c":     src,
		"if.c":    "#if 'a\\400' || L'\\x123456789' || u'\\x12345' || L'\\777'\n#endif\nint i;\n",
		"x.c":     "const char *a = \"\\x\";\nconst char *b = \"\\xg\" \"\\x100\";\nint c = L'\\x';\n#if 0\nint d = '\\x';\n#endif\n",
		"ifx.c":   "#if '\\x'\n#endif\n",
		"sys/q.h": "#define SQ \"\\x100\"\nstatic const char *sq = \"\\x100\";\n",
	})
	said := []string{"t.c:4: " + hex, "t.c:4: " + octal, "t.c:5: " + hex, "t.c:8: " + hex, "t.c:8: " + hex, "t.c:9: " + hex,
		"t.c:13: " + hex, `t.c:13: unknown escape sequence: '\q'`, "t.c:13: " + hex,
		"t.c:14: " + octal, "t.c:14: " + hex, "t.c:14: " + multi, "t.c:15: " + hex, "t.c:15: " + hex, "t.c:16: " + octal}
	inIf := []string{"if.c:1: " + octal, "if.c:1: " + hex, "if.c:1: " + hex, "if.c:1: " + multi}
	noDigits := []string{"x.c:1: " + noHexDigits, "x.c:2: " + noHexDigits, "x.c:2: " + hex, "x.c:3: " + noHexDigits}
	onlyErrors := slices.DeleteFunc(slices.Clone(noDigits), func(s string) bool { return strings.HasSuffix(s, hex) })
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range []struct {
		file, opts string
		want       []string
		fails      bool
	}{
		{"t.c", "", said, false},
		{"t.c", "-pedantic-errors", said, true},
		{"t.c", "-Werror", said, true},
		{"t.c", "-w", nil, false},
		{"if.c", "", inIf, false},
		{"if.c", "-pedantic-errors", inIf, true},
		{"if.c", "-w", nil, false},
		{"x.c", "", noDigits, true},
		{"x.c", "-w", onlyErrors, true},
		{"ifx.c", "", []string{"ifx.c:1: " + noHexDigits}, true},
	} {
		for _, cc := range compilers {
			r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-isystem", "sys", "-c", "-o", os.DevNull, tt.file)...)
			var got []string
			for _, line := range saidOf(r.stderr) {
				if strings.Contains(line, ".c:") {
					got = append(got, strings.Replace(line, "#if: ", "", 1))
				}
			}
			want := slices.Clone(tt.want)
			if tt.file == "if.c" { // gcc gives them in the order of the constants
				slices.Sort(got)
				slices.Sort(want)
			}
			if !slices.Equal(got, want) || (r.status != 0) != tt.fails {
				t.Errorf("%s %s %s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), tt.file, tt.opts, r.status,
					strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
			}
		}
	}
}
