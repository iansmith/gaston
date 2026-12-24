package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPrefixesByStandard: which encoding prefixes and whether the digraphs
// exist depends on -std in gcc 13. gaston had u, U and u8"s" and the digraphs
// in every mode, and took u8'a' for 'a' in every mode. Each file is accepted
// in the modes that have what it uses and refused in the others, by gaston
// and, with GASTON_CHECK_GCC=1, by gcc.
func TestPrefixesByStandard(t *testing.T) {
	const (
		c90      = "-std=c89 -ansi -std=c90"
		c94      = "-std=iso9899:199409"
		noU      = c90 + " " + c94 + " -std=gnu89 -std=c99"
		withU    = "-std=gnu99 -std=c11 -std=gnu11 -std=c17 -std=gnu17"
		c2x      = "-std=c2x -std=gnu2x"
		all      = noU + " " + withU + " " + c2x
		ok, fail = true, false
	)
	bin := driverBin(t)
	for _, tt := range []struct {
		src   string
		modes string
		ok    bool
	}{
		// u and U, and u8 before a string.
		{`char a[sizeof(u'a') == 2 ? 1 : -1], b[sizeof(U'a') == 4 ? 1 : -1];`, withU + " " + c2x, ok},
		{`char a[sizeof(u'a') == 2 ? 1 : -1], b[sizeof(U'a') == 4 ? 1 : -1];`, noU, fail},
		{`char a[sizeof(u"s") == 4 ? 1 : -1], b[sizeof(U"s") == 8 ? 1 : -1], c[sizeof(u8"s") == 2 ? 1 : -1];`, withU + " " + c2x, ok},
		{`char a[sizeof(u"s") == 4 ? 1 : -1];`, noU, fail},
		{`char a[sizeof(U"s") == 8 ? 1 : -1];`, noU, fail},
		{`char a[sizeof(u8"s") == 2 ? 1 : -1];`, noU, fail},
		// Without the prefix the letters are a name, and a macro of that name.
		{"#define u 1 +\n#define U 2 +\n#define u8 3 +\nchar a[u'a' == 'a' + 1 ? 1 : -1], b[U'a' == 'a' + 2 ? 1 : -1], c[sizeof(u8\"ab\") == sizeof(char *) ? 1 : -1];\n" +
			"char d[sizeof(u\"ab\") == sizeof(char *) ? 1 : -1], e[sizeof(U\"ab\") == sizeof(char *) ? 1 : -1];", noU, ok},
		{"#define u 1 +\nchar a[u'a' == 'a' + 1 ? 1 : -1];", withU + " " + c2x, fail},
		{"#define U 1 +\nchar a[sizeof(U\"ab\") == sizeof(char *) ? 1 : -1];", withU + " " + c2x, fail},
		{"#define s(x) #x\nchar a[sizeof s(u'a') == 5 ? 1 : -1], b[sizeof s(u8\"a\") == 6 ? 1 : -1];", all, ok},
		{"#if u'a' == 97 && U'a' == 97\n#else\n#error no\n#endif", withU + " " + c2x, ok},
		{"#if u'a' == 97\n#endif", noU, fail},
		{`char a[sizeof(L'a') == 4 ? 1 : -1], b[sizeof(L"s") == 8 ? 1 : -1];`, all, ok},
		// u8 before a character: an unsigned char of one byte, from C2X.
		{"char a[sizeof(u8'a') == 1 && u8'a' == 97 && u8'\\0' == 0 && u8'\\x7f' == 127 && u8'\\xff' == 255 && u8'\\377' > 0 ? 1 : -1];\n" +
			"#if u8'a' == 97 && u8'\\xff' > 0 && u8'\\xff' == 255\n#else\n#error no\n#endif", c2x, ok},
		{"char a[sizeof(u8'a') == 1 ? 1 : -1];", noU + " " + withU, fail},
		{"#if u8'a' == 97\n#endif", noU + " " + withU, fail},
		{"#define u8 1 +\nchar a[u8'a' == 'a' + 1 ? 1 : -1];\n#if u8'a' == 'a' + 1\n#else\n#error no\n#endif", noU + " " + withU, ok},
		{"#define u8 1 +\nchar a[u8'a' == 'a' + 1 ? 1 : -1];", c2x, fail},
		{"int a = u8'é';", c2x, fail},
		{"int a = u8'ab';", c2x, fail},
		{"int a = u8'\\u00e9';", c2x, fail},
		{"#if u8'é'\n#endif", c2x, fail},
		{"#if u8'ab'\n#endif", c2x, fail},
		// The digraphs.
		{"%:define D 1\nint a<:2:> = <% D, 2 %>;\n%:define cat(a, b) a %:%: b\nint cat(x, y);", c94 + " -std=gnu89 -std=c99 " + withU + " " + c2x, ok},
		{"int a<:2:>;", c90, fail},
		{"int a[2] = <% 1, 2 %>;", c90, fail},
		{"%:define D 1\nint a;", c90, fail},
		{"#define cat(a, b) a %:%: b\nint cat(x, y);", c90, fail},
		{"#define s(x) #x\n#define cat(a, b) a ## b\nchar a[sizeof s(<:) == 3 ? 1 : -1];\nint b cat(<, :) 2 cat(:, >);", c94 + " -std=gnu89 -std=c99 " + withU + " " + c2x, ok},
		{"#define s(x) #x\nchar a[sizeof s(<: :> <% %> %: %:%:) == 20 ? 1 : -1];\n#if 0\n%:else\n#error no\n#endif", c90, ok},
		{"#define cat(a, b) a ## b\nint b cat(<, :) 2];", c90, fail},
	} {
		dir := tree(t, map[string]string{"t.c": tt.src + "\n"})
		for _, std := range strings.Fields(tt.modes) {
			compilers := []string{bin}
			if checkGcc() {
				compilers = append(compilers, "gcc")
			}
			for _, cc := range compilers {
				if r := runIn(t, dir, cc, std, "-w", "-c", "-o", os.DevNull, "t.c"); (r.status == 0) != tt.ok {
					t.Errorf("%s %s: status %d, want accepted %v:\n%s\n%s", filepath.Base(cc), std, r.status, tt.ok, tt.src, r.stderr)
				}
			}
		}
	}

	// gcc's words for a u8 constant of more than one byte: an error, where
	// the same with L, u or U is a warning.
	for _, src := range []string{"int a = u8'é';", "int a = u8'ab';", "#if u8'\\u00e9'\n#endif"} {
		dir := tree(t, map[string]string{"t.c": src + "\n"})
		r := runIn(t, dir, bin, "-std=c2x", "-c", "-o", os.DevNull, "t.c")
		if !strings.Contains(r.stderr, "t.c:1: ") || !strings.Contains(r.stderr, "character constant too long for its type") {
			t.Errorf("%s: said\n%s", src, r.stderr)
		}
		if checkGcc() {
			if gcc := runIn(t, dir, "gcc", "-std=c2x", "-c", "-o", os.DevNull, "t.c"); !strings.Contains(gcc.stderr, "error: character constant too long for its type") {
				t.Errorf("gcc: %s: said\n%s", src, gcc.stderr)
			}
		}
	}
}
