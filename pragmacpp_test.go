package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// cppSaid preprocesses file in dir with cc and returns the exit status and
// the diagnostics as "file:line: text", without the severity and the class,
// in the order given.
func cppSaid(t *testing.T, dir, cc, file string, opts ...string) (int, []string) {
	t.Helper()
	diagnostic := regexp.MustCompile(`^([^ :]+):(\d+):(?:\d+:)? (?:warning: |error: |fatal error: )?(.*?)(?: \[.*)?$`)
	r := runIn(t, dir, cc, append(opts, "-E", "-o", "/dev/null", file)...)
	var lines []string
	for _, line := range strings.Split(r.stderr, "\n") {
		if m := diagnostic.FindStringSubmatch(line); m != nil && !strings.HasPrefix(m[3], "note: ") {
			lines = append(lines, fmt.Sprintf("%s:%s: %s", m[1], m[2], m[3]))
		}
	}
	return r.status, lines
}

// cppCompilers are gaston and, when the tests are checked against it, gcc.
func cppCompilers(t *testing.T) []string {
	if checkGcc() {
		return []string{driverBin(t), "gcc"}
	}
	return []string{driverBin(t)}
}

// TestPragmaPoison: an identifier of "#pragma GCC poison" is an error wherever
// it is written afterwards, as gcc 13 has it.
func TestPragmaPoison(t *testing.T) {
	const poisoned = `attempt to use poisoned "gone"`
	for _, tt := range []struct {
		src  string
		want []string
	}{
		{"#pragma GCC poison gone\nint gone;\nint x, gone, gone;", []string{"2: " + poisoned, "3: " + poisoned, "3: " + poisoned}},
		{"int gone;\n#pragma GCC poison gone other\n#pragma GCC poison gone\nint y;", nil},
		{"#pragma GCC poison gone\n#ifdef gone\n#endif\n#ifndef gone\n#endif\n#if defined(gone)\n#endif\n#if gone\n#endif",
			[]string{"2: " + poisoned, "4: " + poisoned, "6: " + poisoned, "8: " + poisoned}},
		{"#pragma GCC poison gone\n#define gone 1\n#undef gone\n#define N gone\n#define F(gone) 1",
			[]string{"2: " + poisoned, "3: " + poisoned, "4: " + poisoned, "5: " + poisoned}},
		// Not in what is skipped, nor in an #elif, which is read as if it were.
		{"#pragma GCC poison gone\n#if 0\ngone\n#ifdef gone\n#endif\n#define gone\n#elif gone\n#endif\n#if 1\n#elif gone\n#else\ngone\n#endif", nil},
		// The text of a macro defined before may have it.
		{"#define OLD(x) gone(x)\n#define NAME gone\n#pragma GCC poison gone\nint a = OLD(1), NAME;", nil},
		{"#define STR(x) #x\n#pragma GCC poison gone\nconst char *s = STR(gone) \"gone\" /* gone */; // gone\nint c = 'gone';", []string{"3: " + poisoned}},
		{"#define ID(x) x\n#pragma GCC poison gone\nint ID(\ngone\n);", []string{"4: " + poisoned}},
		// A macro of the name is gone.
		{"#define M 1\n#pragma GCC poison M\n#ifdef M\n#error defined\n#endif\nint M;",
			[]string{`2: poisoning existing macro "M"`, `3: attempt to use poisoned "M"`, `6: attempt to use poisoned "M"`}},
		// In other directives; the name of a header is no identifier.
		{"#pragma GCC poison gone\n#include \"gone.h\"\n#include <sys/gone.h>\n#line 6 \"gone\"\n#pragma weak gone\n#pragma message(\"gone\")\n#ident \"gone\"",
			[]string{"gone:6: " + poisoned}},
		{"#pragma GCC poison gone\n#warning gone\n#pragma other gone", []string{"2: " + poisoned, "2: #warning gone", "3: " + poisoned}},
		{"_Pragma(\"GCC poison gone\")\nint gone;", []string{"2: " + poisoned}},
		{"#pragma GCC poison\n#pragma GCC poison a \"x\" b\nint b;\nint a;\n#pragma GCC poison c 1",
			[]string{"2: invalid #pragma GCC poison directive", `4: attempt to use poisoned "a"`, "5: invalid #pragma GCC poison directive"}},
	} {
		dir := tree(t, map[string]string{"t.c": tt.src + "\n", "gone.h": "int in_gone_h;\n", "sys/gone.h": "\n"})
		var want []string
		for _, w := range tt.want {
			if !strings.HasPrefix(w, "gone:") {
				w = "t.c:" + w
			}
			want = append(want, w)
		}
		for _, cc := range cppCompilers(t) {
			status, got := cppSaid(t, dir, cc, "t.c", "-I.")
			slices.Sort(got)
			expect := slices.Clone(want)
			slices.Sort(expect)
			fails := slices.ContainsFunc(want, func(s string) bool {
				return !strings.Contains(s, "poisoning existing") && !strings.Contains(s, "#warning")
			})
			if !slices.Equal(got, expect) || (status != 0) != fails {
				t.Errorf("%s: %q: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), tt.src, status, strings.Join(got, "\n\t"), strings.Join(expect, "\n\t"))
			}
		}
	}
}

// TestPragmaWarningError: "#pragma GCC warning" and "#pragma GCC error" say
// the text of their string; the warning has no option of its own.
func TestPragmaWarningError(t *testing.T) {
	const src = `#pragma GCC warning "careful"
#pragma GCC warning "tab\there \x41 \"q\"" "more" junk
#define TXT "macro"
#pragma GCC warning TXT
#pragma GCC warning
#pragma GCC warning L"wide"
#pragma GCC warning text
#pragma GCC error
#pragma GCC error 1
_Pragma("GCC warning \"by the operator\"")
#if 0
#pragma GCC error "skipped"
#endif
#include <quiet.h>
`
	warnings := []string{"t.c:1: careful", "t.c:2: tab\there A \"q\"", "t.c:10: by the operator"}
	errors := []string{
		`t.c:4: invalid "#pragma GCC warning" directive`, `t.c:5: invalid "#pragma GCC warning" directive`,
		`t.c:6: invalid "#pragma GCC warning" directive`, `t.c:7: invalid "#pragma GCC warning" directive`,
		`t.c:8: invalid "#pragma GCC error" directive`, `t.c:9: invalid "#pragma GCC error" directive`,
	}
	dir := tree(t, map[string]string{"t.c": src, "sys/quiet.h": "#pragma GCC warning \"of a system header\"\n",
		"ok.c": "#pragma GCC warning \"only this\"\n", "stop.c": "#include <stop.h>\n", "sys/stop.h": "#pragma GCC error \"stop\"\n"})
	for _, cc := range cppCompilers(t) {
		for _, tt := range []struct {
			file, opts string
			want       []string
			fails      bool
		}{
			{"t.c", "", append(slices.Clone(warnings), errors...), true},
			{"t.c", "-w", errors, true},
			{"t.c", "-Wno-cpp -pedantic-errors", append(slices.Clone(warnings), errors...), true},
			{"ok.c", "", []string{"ok.c:1: only this"}, false},
			{"ok.c", "-pedantic-errors", []string{"ok.c:1: only this"}, false},
			{"ok.c", "-Werror", []string{"ok.c:1: only this"}, true},
			{"ok.c", "-w", nil, false},
			{"stop.c", "-w", []string{"sys/stop.h:1: stop"}, true},
		} {
			status, got := cppSaid(t, dir, cc, tt.file, append(strings.Fields(tt.opts), "-isystem", "sys")...)
			slices.Sort(got)
			slices.Sort(tt.want)
			if !slices.Equal(got, tt.want) || (status != 0) != tt.fails {
				t.Errorf("%s %s %s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), tt.opts, tt.file, status, strings.Join(got, "\n\t"), strings.Join(tt.want, "\n\t"))
			}
		}
	}
}

// TestPragmaInMainFile: "#pragma once" and "#pragma GCC system_header" in the
// file given to the compiler are warned of, and are not in a header.
func TestPragmaInMainFile(t *testing.T) {
	dir := tree(t, map[string]string{
		"t.c": "#pragma once\n#pragma GCC system_header\n#include \"h.h\"\n#include \"h.h\"\nint x = sizeof(void);\n",
		"h.h": "#pragma once\n#pragma GCC system_header\nint h;\n",
	})
	want := []string{"t.c:1: #pragma once in main file", "t.c:2: #pragma system_header ignored outside include file"}
	for _, cc := range cppCompilers(t) {
		for _, tt := range []struct {
			opts   string
			silent bool
			fails  bool
		}{{"", false, false}, {"-pedantic-errors", false, false}, {"-Werror", false, true}, {"-w", true, false}} {
			status, got := cppSaid(t, dir, cc, "t.c", strings.Fields(tt.opts)...)
			expect := want
			if tt.silent {
				expect = nil
			}
			if !slices.Equal(got, expect) || (status != 0) != tt.fails {
				t.Errorf("%s %s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), tt.opts, status, strings.Join(got, "\n\t"), strings.Join(expect, "\n\t"))
			}
		}
		// The main file stays what it is: its own warnings are shown.
		if _, got := inlineSaid(t, dir, cc, "t.c", "-w", "-Wpointer-arith"); len(got) != 0 {
			t.Errorf("%s -w: said %v", filepath.Base(cc), got)
		}
		if _, got := inlineSaid(t, dir, cc, "t.c", "-Wpointer-arith"); !slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "5: ") }) {
			t.Errorf("%s -Wpointer-arith: the warning of line 5 is missing in %v", filepath.Base(cc), got)
		}
	}
}

// TestPragmaSystemHeader: from "#pragma GCC system_header" on, a header is a
// system header: the warnings about the rest of it are not shown, those about
// what stands before are, and the line marker says so. What it includes from
// its own directory is a system header too.
func TestPragmaSystemHeader(t *testing.T) {
	dir := tree(t, map[string]string{
		"t.c": "#include \"h.h\"\n#include \"h.h\"\nint last = sizeof(void);\n",
		"h.h": "extern int before[sizeof(void)];\n#pragma GCC warning \"before\"\n#pragma GCC system_header\nextern int after[sizeof(void)];\n" +
			"#pragma GCC warning \"after\"\n#warning shown anyway\n#include \"inner.h\"\n",
		"inner.h": "extern int inner[sizeof(void)];\n",
	})
	said := regexp.MustCompile(`(?m)^([a-z.]+:\d+):(?:\d+:)? warning: (.*?)(?: \[.*)?$`)
	for _, cc := range cppCompilers(t) {
		r := runIn(t, dir, cc, "-Wpointer-arith", "-c", "-o", "/dev/null", "t.c")
		var got []string
		for _, m := range said.FindAllStringSubmatch(r.stderr, -1) {
			got = append(got, m[1]+": "+m[2])
		}
		slices.Sort(got)
		const sizeofVoid = "invalid application of 'sizeof' to a void type"
		want := []string{
			"h.h:1: " + sizeofVoid, "h.h:1: " + sizeofVoid, "h.h:2: before", "h.h:2: before", "h.h:6: #warning shown anyway", "h.h:6: #warning shown anyway",
			"t.c:3: " + sizeofVoid, // and nothing of inner.h, which a system header includes from its directory
		}
		if r.status != 0 || !slices.Equal(got, want) {
			t.Errorf("%s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), r.status, strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
		}
		out := runIn(t, dir, cc, "-E", "t.c").stdout
		if n := strings.Count(out, "# 4 \"h.h\" 3\n"); n < 2 {
			t.Errorf("%s -E: %d markers of the system header's part, want one for each time it is included:\n%s", filepath.Base(cc), n, out)
		}
	}
}

// TestPragmaPoisonProgram: the program of testdata/oldc is compiled without a
// word, with every warning of -pedantic an error of -Werror.
func TestPragmaPoisonProgram(t *testing.T) {
	for _, cc := range cppCompilers(t) {
		r := runIn(t, filepath.Join("testdata", "oldc"), cc, "-pedantic", "-Werror", "-c", "-o", "/dev/null", "pragma_poison.c")
		if r.status != 0 || r.stderr != "" {
			t.Errorf("%s: status %d:\n%s", filepath.Base(cc), r.status, r.stderr)
		}
	}
}

// unknownPragmaSource has pragmas that gcc 13 does not know, with the names
// that it gives them, and pragmas that it knows.
const unknownPragmaSource = `#pragma foo bar(1) "x"
#pragma GCC foo
#pragma GCC novector
#pragma STDC FP_CONTRACT ON
#pragma STDC FENV_ACCESS OFF
#pragma STDC CX_LIMITED_RANGE DEFAULT
#pragma STDC
#pragma omp parallel for
#pragma ident "x"
#pragma
#pragma 12
#pragma unused(x)
#pragma "str" x
#pragma ( x
#pragma a.b
#pragma poison yyy
#pragma system_header
#pragma GCC
#pragma GCC 12
#pragma GCC __poison__ q
#define P foo
#pragma P z
_Pragma("by the operator") int v;
#if 0
#pragma skipped here
#endif
#include "u.h"
#include <s.h>
#pragma region here
#pragma endregion
#pragma GCC diagnostic push
#pragma GCC diagnostic ignored "-Wunused"
#pragma GCC diagnostic pop
#pragma GCC push_options
#pragma GCC optimize("O2")
#pragma GCC target("arch=armv8-a")
#pragma GCC pop_options
#pragma GCC reset_options
#pragma GCC visibility push(default)
#pragma GCC visibility pop
#pragma GCC poison zzz
#pragma GCC dependency "t.c"
#pragma pack(push, 1)
#pragma pack(pop)
#pragma push_macro("P")
#pragma pop_macro("P")
#pragma weak w
#pragma redefine_extname old new
`

// TestUnknownPragmas: -Wunknown-pragmas, which -Wall asks for, names the
// pragmas that gcc 13 does not know as gcc names them, outside system headers.
func TestUnknownPragmas(t *testing.T) {
	var want []string
	for _, w := range []string{
		"t.c:1: foo bar", "t.c:2: GCC foo", "t.c:3: GCC novector", "t.c:4: STDC FP_CONTRACT", "t.c:5: STDC FENV_ACCESS",
		"t.c:6: STDC CX_LIMITED_RANGE", "t.c:7: STDC ", "t.c:8: omp parallel", "t.c:9: ident ", "t.c:10:  ", "t.c:11: 12 ",
		"t.c:12: unused ", "t.c:13: \"str\" x", "t.c:14: ( x", "t.c:15: a ", "t.c:16: poison yyy", "t.c:17: system_header ",
		"t.c:18: GCC ", "t.c:19: GCC ", "t.c:20: GCC __poison__", "t.c:22: P z", "t.c:23: by the", "u.h:2: in a",
	} {
		file, name, _ := strings.Cut(w, " ")
		want = append(want, strings.TrimSuffix(file, ":")+" ignoring '#pragma "+name+"'")
	}
	slices.Sort(want)
	dir := tree(t, map[string]string{"t.c": unknownPragmaSource, "u.h": "#pragma once\n#pragma in a header\n#pragma GCC system_header\n#pragma after that\n",
		"sys/s.h": "#pragma of a system header\n"})
	for _, cc := range cppCompilers(t) {
		for _, tt := range []struct {
			opts  string
			shown bool
			fails bool
		}{
			{"", false, false},
			{"-Wall", true, false},
			{"-Wunknown-pragmas", true, false},
			{"-Wall -Wno-unknown-pragmas", false, false},
			{"-Wall -w", false, false},
			{"-Wall -Werror", true, true},
			{"-Werror=unknown-pragmas", true, true},
			{"-Wall -Werror -Wno-error=unknown-pragmas", true, false},
			{"-pedantic-errors", false, false},
		} {
			status, got := inlineSaidOf(t, dir, cc, "t.c", append(strings.Fields(tt.opts), "-isystem", "sys")...)
			expect := want
			if !tt.shown {
				expect = nil
			}
			if !slices.Equal(got, expect) || (status != 0) != tt.fails {
				t.Errorf("%s %s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), tt.opts, status, strings.Join(got, "\n\t"), strings.Join(expect, "\n\t"))
			}
		}
		// Preprocessing only, gcc says nothing of them and writes them out,
		// with those of the compiler; not those of the preprocessor.
		r := runIn(t, dir, cc, "-E", "-Wall", "-isystem", "sys", "t.c")
		var kept []string
		for _, line := range strings.Split(r.stdout, "\n") {
			if rest, ok := strings.CutPrefix(line, "#pragma "); ok && strings.TrimSpace(rest) != "" {
				kept = append(kept, strings.Join(strings.Fields(rest), " "))
			}
		}
		keptWant := []string{}
		for _, line := range strings.Split(unknownPragmaSource+"in a header\nafter that\nof a system header\nby the operator\n", "\n") {
			rest := strings.TrimSpace(strings.TrimPrefix(line, "#pragma"))
			switch first, _, _ := strings.Cut(rest, " "); {
			case rest == "" || !strings.HasPrefix(line, "#pragma") && strings.ContainsAny(line, "#_"), rest == "skipped here":
			case first == "push_macro(\"P\")", first == "pop_macro(\"P\")", strings.HasPrefix(rest, "GCC poison "), strings.HasPrefix(rest, "GCC dependency "):
			default:
				keptWant = append(keptWant, strings.Join(strings.Fields(rest), " "))
			}
		}
		normal := func(list []string) []string {
			for i, s := range list {
				list[i] = strings.NewReplacer(" ", "", "\t", "").Replace(s)
			}
			slices.Sort(list)
			return list
		}
		if kept, keptWant = normal(kept), normal(keptWant); r.status != 0 || r.stderr != "" || !slices.Equal(kept, keptWant) {
			t.Errorf("%s -E: status %d, said %q, wrote\n\t%s\nwant\n\t%s", filepath.Base(cc), r.status, r.stderr, strings.Join(kept, "\n\t"), strings.Join(keptWant, "\n\t"))
		}
	}
}

// inlineSaidOf compiles file in dir with cc and returns the exit status and
// the warnings and errors as "file:line text", sorted.
func inlineSaidOf(t *testing.T, dir, cc, file string, opts ...string) (int, []string) {
	t.Helper()
	diagnostic := regexp.MustCompile(`^([^ :]+:\d+):(?:\d+:)? (?:warning: |error: )?(.*?)(?: \[.*)?$`)
	r := runIn(t, dir, cc, append(opts, "-c", "-o", "/dev/null", file)...)
	var lines []string
	for _, line := range strings.Split(r.stderr, "\n") {
		if m := diagnostic.FindStringSubmatch(line); m != nil {
			lines = append(lines, m[1]+" "+m[2])
		}
	}
	slices.Sort(lines)
	return r.status, lines
}

// TestDecimalConstantsPragma: gcc knows "#pragma STDC FLOAT_CONST_DECIMAL64",
// which ISO C does not have. Off is all that gaston can do with it.
func TestDecimalConstantsPragma(t *testing.T) {
	const name = "'#pragma STDC FLOAT_CONST_DECIMAL64'"
	src := "#pragma STDC FLOAT_CONST_DECIMAL64 OFF\n#pragma STDC FLOAT_CONST_DECIMAL64 DEFAULT\n#pragma STDC FLOAT_CONST_DECIMAL64 BOGUS\n" +
		"#pragma STDC FLOAT_CONST_DECIMAL64\n#pragma STDC FLOAT_CONST_DECIMAL64 OFF junk\ndouble d = 1.5;\n"
	dir := tree(t, map[string]string{"t.c": src, "on.c": "#pragma STDC FLOAT_CONST_DECIMAL64 ON\n_Static_assert(_Generic(1.5, double: 0, default: 1), \"\");\n"})
	malformed := []string{"t.c:3 malformed " + name + ", ignored", "t.c:4 malformed " + name + ", ignored", "t.c:5 junk at end of " + name}
	var all []string
	for line := 1; line <= 5; line++ {
		all = append(all, fmt.Sprintf("t.c:%d ISO C does not support %s", line, name))
	}
	all = append(all, malformed...)
	slices.Sort(all)
	for _, cc := range cppCompilers(t) {
		for _, tt := range []struct {
			opts  string
			want  []string
			fails bool
		}{
			{"", malformed, false},
			{"-Wall", malformed, false},
			{"-Wno-pragmas", nil, false},
			{"-pedantic", all, false},
			{"-pedantic-errors", all, true},
			{"-pedantic-errors -w", nil, false},
		} {
			status, got := inlineSaidOf(t, dir, cc, "t.c", strings.Fields(tt.opts)...)
			if !slices.Equal(got, tt.want) || (status != 0) != tt.fails {
				t.Errorf("%s %s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), tt.opts, status, strings.Join(got, "\n\t"), strings.Join(tt.want, "\n\t"))
			}
		}
	}
	// gcc makes the constant a _Decimal64; gaston says that it cannot.
	if r := runIn(t, dir, driverBin(t), "-c", "-o", "/dev/null", "on.c"); r.status == 0 || !strings.Contains(r.stderr, "on.c:1: #pragma STDC FLOAT_CONST_DECIMAL64 ON is not supported") {
		t.Errorf("on.c: status %d, said %q", r.status, r.stderr)
	}
	if checkGcc() {
		if r := runIn(t, dir, "gcc", "-c", "-o", "/dev/null", "on.c"); r.status != 0 {
			t.Errorf("gcc on.c: status %d, said %q", r.status, r.stderr)
		}
	}
}

// TestPragmaOperatorOfMacro: the operand of _Pragma is read with its macros
// expanded, as GCC reads it, so that a macro can make the string. The headers
// of macOS write their pragmas so (GAST-147).
func TestPragmaOperatorOfMacro(t *testing.T) {
	dir := tree(t, map[string]string{"p.c": `#define S2(x) #x
#define S(x) S2(x)
#define HOW pack(push, 1)
_Pragma(S(HOW))
struct p { char a; int b; };
_Pragma(S(pack(pop)))
_Static_assert(sizeof(struct p) == 5, "packed by _Pragma of a macro");
#define P(x) _Pragma(#x)
P(pack(push, 2)) struct q { char a; int b; }; P(pack(pop))
_Static_assert(sizeof(struct q) == 6, "packed by _Pragma in a macro");
struct r { char a; int b; };
_Static_assert(sizeof(struct r) == 8, "and no more after the pop");
_Pragma(S2(message("said")))
`, "bad.c": "#define TWO \"pack(1)\" \"pack()\"\n_Pragma(TWO)\n_Pragma(name)\n"})
	bin := driverBin(t)
	if r := runIn(t, dir, bin, "-fsyntax-only", "p.c"); r.status != 0 || r.stderr != "p.c:13: note: '#pragma message: said'\n" {
		t.Errorf("p.c: status %d and %q, want the message of line 13 and no more", r.status, r.stderr)
	}
	// What the macros make is to be one string.
	r := runIn(t, dir, bin, "-fsyntax-only", "bad.c")
	for _, want := range []string{"bad.c:2: _Pragma takes a parenthesized string literal", "bad.c:3: _Pragma takes a parenthesized string literal"} {
		if r.status != 1 || !strings.Contains(r.stderr, want) {
			t.Errorf("bad.c: status %d and %q, want %q", r.status, r.stderr, want)
		}
	}
	if checkGcc() {
		for _, name := range []string{"p.c", "bad.c"} {
			g, c := runIn(t, dir, bin, "-fsyntax-only", name), runIn(t, dir, "gcc", "-fsyntax-only", name)
			if g.status != c.status {
				t.Errorf("%s: gaston's status is %d, gcc's %d\n%s", name, g.status, c.status, c.stderr)
			}
		}
	}
}
