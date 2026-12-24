package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestCommentWarnings: a backslash that white space separates from the end of
// its line joins the lines in gcc 13, with a warning that has no option of its
// own; -Wcomment, which -Wall asks for and -Wcomments also names, warns about
// a "//" comment that a backslash continues and about "/*" in a comment.
// gaston joined the lines and said nothing of any of it.
func TestCommentWarnings(t *testing.T) {
	const (
		spaced = spacedSplice
		multi  = multiLineComment
		nested = commentInComment
	)
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range []struct {
		src     string
		always  []string // said in every mode but -w
		comment []string // said with -Wcomment
	}{
		{"int a = 1 + \\ \n 2;", []string{"1: " + spaced}, nil},
		{"int a = 1 + \\\t\n 2, b = 3 + \\\f\n 4, c = 5 + \\ \t \n 6;", []string{"1: " + spaced, "2: " + spaced, "3: " + spaced}, nil},
		{"char *s = \"a\\ \nb\";", []string{"1: " + spaced}, nil},
		{"int x;\n#define M 1 \\ \n + 2\nint c = M;", []string{"2: " + spaced}, nil},
		{"#if 0\nint a = 1 + \\ \n 2;\n// comment \\\nint hidden;\n/* a /* b */\n#endif\nint x;", []string{"2: " + spaced}, []string{"4: " + multi, "6: " + nested}},
		{"int x; // comment \\\nint hidden;\nint *p = &x;", nil, []string{"1: " + multi}},
		{"int x;\n// comment \\ \nint hidden;\nint *p = &x;", nil, []string{"2: " + multi}},
		{"int x; \\\n \\ \n // a \\\n b \\\n c\nint *p = &x;", []string{"2: " + spaced}, []string{"3: " + multi}},
		{"// \\\n\nint f;", nil, []string{"1: " + multi}},
		{"/* a /* b */ int x;", nil, []string{"1: " + nested}},
		{"/* a\n /* b\n /* c /*/\nint x; /*/ d */ /*/* e */ /* f /**/", nil, []string{"2: " + nested, "3: " + nested, "4: " + nested}},
		{"/* x \\ \n y \\\n /* z */\nint x;", nil, []string{"1: " + nested}},
		{"int x; \\\n/* a\n b \\\n /* c\n /* d */", nil, []string{"3: " + nested, "5: " + nested}},
		{"#define X \\\n /* a /* b \\\n /* c */ 1\nint x = X;", nil, []string{"2: " + nested, "2: " + nested}},
		{"int d; /* e */\\ \nint e;\n/\\ \n* f */ int f;", nil, nil},
		{"int d; /* e */ \\ \nint e;", []string{"1: " + spaced}, nil},
		{"int x;\n# /* /* */\n#define M(x) x \\ \n  // m \\\n zz\nint y = M(1);", []string{"3: " + spaced}, []string{"2: " + nested, "4: " + multi}},
		{"int x; // a /* b\n/* // */ int y; // c \\ d\nint z = 1 + \\\n 2; /* e\\\n f */", nil, nil},
		{"#include <sys.h>\nint x;", nil, nil},
	} {
		dir := tree(t, map[string]string{"t.c": tt.src + "\n",
			"sys/sys.h": "// sys \\\nint s1 = 1 + \\ \n 2;\n/* /* */\n"})
		both := slices.Concat(tt.always, tt.comment)
		slices.Sort(both)
		for _, mode := range []struct {
			opts  string
			want  []string
			fails bool
		}{
			{"", tt.always, false},
			{"-pedantic-errors", tt.always, false},
			{"-Wextra", tt.always, false},
			{"-Werror", tt.always, len(tt.always) > 0},
			{"-w -Wall", nil, false},
			{"-Wall", both, false},
			{"-Wcomment", both, false},
			{"-Wcomments", both, false},
			{"-Wall -Wno-comment", tt.always, false},
			{"-Wall -Wno-comments", tt.always, false},
			{"-Wno-comments -Wall", tt.always, false},
			{"-Wno-comment -Wcomments", both, false},
			{"-Werror=comment", both, len(tt.comment) > 0},
			{"-Werror=comments", both, len(tt.comment) > 0},
			{"-Wall -Werror", both, len(both) > 0},
			{"-Wall -Werror -Wno-error=comments", both, len(tt.always) > 0},
			{"-Werror=comment -Wno-comments", tt.always, false},
		} {
			for _, cc := range compilers {
				status, got := inlineSaid(t, dir, cc, "t.c", append(strings.Fields(mode.opts), "-isystem", "sys")...)
				if !slices.Equal(got, mode.want) || (status != 0) != mode.fails {
					t.Errorf("%s %s: %q: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), mode.opts, tt.src, status,
						strings.Join(got, "\n\t"), strings.Join(mode.want, "\n\t"))
				}
			}
		}
	}
	// The position is that of the backslash or of the comment, in the file
	// that has it.
	dir := tree(t, map[string]string{"t.c": "#include \"h.h\"\nint x;\n", "h.h": "\n// a \\\n b\nint h = 1 + \\ \n 2; /* /* */\n"})
	got := runIn(t, dir, driverBin(t), "-Wall", "-c", "-o", "/dev/null", "t.c")
	want := fmt.Sprintf("h.h:2: warning: %s\nh.h:4: warning: %s\nh.h:5: warning: %s\n", multi, spaced, nested)
	if got.status != 0 || got.stderr != want {
		t.Errorf("status %d, said\n%swant\n%s", got.status, got.stderr, want)
	}
}

// TestSlashCommentsC90: "//" begins no comment in C90. With -std=c89 gcc 13
// makes an error of the first one in each file and reads a comment, except
// before "*", in a directive and in skipped lines, where it reads two division
// signs; in GNU C90 it is a comment, which -pedantic reports once in each
// file. A system header has its comments. gaston read a comment in every mode
// and said nothing.
func TestSlashCommentsC90(t *testing.T) {
	const (
		msg  = slashesNotC90
		once = "note: (this will be reported only once per input file)"
	)
	dir := tree(t, map[string]string{
		"sys/h.h": "// sys\nint s1; // again\n",
		"u.h":     "int h1; // in u.h\nint h2; // again\n",
		"t.c": "#include <h.h>\n#include \"u.h\"\nint a = 8 //* c */ 2\n;\n#define N 1 // one\n" +
			"#if 0\n// skipped\n#endif\nint \\\n b; \\\n // first\nint c; // second\n#include \"u.h\"\nint d; // third\n",
		"none.c": "#include <h.h>\nint a[8 //* c */ 2\n == 4 ? 1 : -1];\n#if 0\n// skipped\n#endif\n#define N 1 // one\n" +
			"#define S(x) #x\n#define XS(x) S(x)\nchar s[sizeof XS(N) == 9 ? 1 : -1];\n",
	})
	at := func(places ...string) (said []string) {
		for _, place := range places {
			said = append(said, place+": "+msg, place+": "+once)
		}
		return said
	}
	strict, gnu := at("u.h:1", "t.c:11", "u.h:1"), at("u.h:1", "t.c:3", "u.h:1")
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	diagnostic := regexp.MustCompile(`^(\S+?:\d+):(?:\d+:)? (?:warning: |error: )?(.*?)(?: \[.*)?$`)
	for _, tt := range []struct {
		opts, file string
		want       []string
		fails      bool
	}{
		{"-std=c89", "t.c", strict, true},
		{"-ansi", "t.c", strict, true},
		{"-std=iso9899:199409 -w", "t.c", strict, true},
		{"-std=c90 -pedantic-errors", "t.c", strict, true},
		{"-std=c89 -Wno-pedantic", "t.c", strict, true},
		{"-std=gnu89", "t.c", nil, false},
		{"-std=gnu90 -Wall -Wextra", "t.c", nil, false},
		{"-std=gnu89 -pedantic", "t.c", gnu, false},
		{"-std=gnu89 -Wpedantic", "t.c", gnu, false},
		{"-std=gnu89 -pedantic-errors", "t.c", gnu, true},
		{"-std=gnu89 -pedantic -Werror", "t.c", gnu, true},
		{"-std=gnu89 -Werror=pedantic", "t.c", gnu, false}, // the message has no -W name
		{"-std=gnu89 -pedantic -w", "t.c", nil, false},
		{"-std=gnu89 -pedantic -Wno-pedantic", "t.c", nil, false},
		{"-std=gnu89 -pedantic-errors -Wno-pedantic", "t.c", nil, false},
		{"-std=c99 -pedantic-errors", "t.c", nil, false},
		{"-pedantic-errors", "t.c", nil, false},
		// Two division signs: "8 //* c */ 2" is 4, and N is "1 // one". The
		// file says so in the bounds of two arrays.
		{"-std=c89 -pedantic-errors", "none.c", nil, false},
		{"-std=gnu89", "none.c", nil, true},
		{"-std=c99 -pedantic-errors", "none.c", nil, true},
	} {
		for _, cc := range compilers {
			r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-isystem", "sys", "-c", "-o", os.DevNull, tt.file)...)
			var got []string
			for _, line := range strings.Split(r.stderr, "\n") {
				if m := diagnostic.FindStringSubmatch(line); m != nil && (tt.file == "t.c" || strings.Contains(line, "C++")) {
					got = append(got, m[1]+": "+m[2])
				}
			}
			if !slices.Equal(got, tt.want) || (r.status != 0) != tt.fails {
				t.Errorf("%s %s %s: status %d, said\n\t%s\nwant\n\t%s\n%s", filepath.Base(cc), tt.opts, tt.file, r.status,
					strings.Join(got, "\n\t"), strings.Join(tt.want, "\n\t"), r.stderr)
			}
		}
	}
}
