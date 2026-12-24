package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestCaseRanges: what gcc 13 on this host says about the case ranges of a
// switch, and of the labels that the type of the controlling expression has no
// value for. The verdicts are gcc's; so are the words of the warnings and of
// "duplicate (or overlapping) case value". A label that is not constant is
// "case label does not reduce to an integer constant" there, and "duplicate
// case value" comes without the value.
func TestCaseRanges(t *testing.T) {
	const (
		empty   = "warning: empty range specified"
		overlap = "duplicate (or overlapping) case value"
		upper   = "warning: upper value in case label range exceeds maximum value for type"
		lower   = "warning: lower value in case label range less than minimum value for type"
		above   = "warning: case label value exceeds maximum value for type"
		below   = "warning: case label value is less than minimum value for type"
		notInt  = "case label is not an integer constant expression"
	)
	changes := func(how, to string, from, value int) string {
		return fmt.Sprintf("warning: %s conversion from 'long long int' to '%s' changes value from '%d' to '%d'", how, to, from, value)
	}
	for _, tt := range []struct {
		ctl, body string
		err       string
		warnings  []string
	}{
		{"int", "case 1 ... 3: return 1; default: return 0;", "", nil},
		{"int", "case 2 ... 2: return 1; default: return 0;", "", nil},
		{"int", "case 1 ... 3: return 1; case 4 ... 6: return 2;", "", nil},
		{"int", "case 1 ... 3: case 7 ... 9: return 1; default: case 20 ... 30: return 0;", "", nil},
		{"int", "case 'a' ... 'z': return 1; case 'A' ... 'Z': return 2; case '0' ... '9': return 3;", "", nil},
		{"int", "case 'a'...'c': return 1; case sizeof(int) ... sizeof(long): return 2;", "", nil},
		{"int", "case 1 ? 2 : 3 ... 9: return 1; case 10 ... 2 ? 15 : 16: return 2;", "", nil},
		{"int", "case 1 ... 0x7fffffff: return 1; case -0x7fffffff - 1 ... 0: return 2;", "", nil},
		{"int", "case 1 ... 3:; } switch (x) { case 2 ... 4: return 1;", "", nil},
		{"int", "case 1 ... 3: switch (x) { case 2 ... 4: return 1; }", "", nil},
		{"enum { A, B, C, D }", "case A ... C: return 1; case D: return 2;", "", nil},

		// both bounds in the type of the controlling expression
		{"int", "case 0xfffffff0u ... 0xffffffffu: return 1;", "", nil},
		{"int", "case -5 ... 0x100000000LL: return 1;", "", []string{changes("overflow in", "int", 4294967296, 0)}},
		{"unsigned", "case 0 ... -1: return 1;", "", nil},
		{"unsigned long long", "case 0 ... 0xffffffffffffffffULL: return 1;", "", nil},
		{"long long", "case -0x7fffffffffffffffLL - 1 ... 0x7fffffffffffffffLL: return 1;", "", nil},
		{"long long", "case 1LL << 40 ... 1LL << 41: return 1; default: return 0;", "", nil},
		{"unsigned long", "case 0x7fffffffffffffffL ... 0x8000000000000000UL: return 2; case -2 ... -1: return 3;", "", nil},
		{"__int128", "case 1 ... 3: return 1; case ((__int128)1 << 70) ... ((__int128)1 << 71): return 2;", "", nil},

		// a range whose high is below its low
		{"int", "case 3 ... 1: return 1; default: return 0;", "", []string{empty}},
		{"int", "case 5 ... 1: return 1; case 3: return 2;", "", []string{empty}},
		{"int", "case 0x7ffffff0 ... 0x80000010: return 1;", "", []string{empty}},
		{"int", "case 0x7ffffff0LL ... 0x80000010LL: return 1;", "", []string{empty}},
		{"int", "case 2147483647 ... 2147483648: return 1;", "", []string{empty}},
		{"unsigned", "case -1 ... 1: return 1;", "", []string{empty}},
		{"unsigned", "case 5u ... 3u: return 1; default: return 0;", "", []string{empty}},
		{"long", "case 1 ... 3: return 1; case 0x7fffffffffffffffL ... 0x8000000000000000UL: return 2;", "", []string{empty}},
		{"enum { A, B, C }", "case -1 ... 1: return 1; case 0x100000000LL ... 0x100000005LL: return 2;", "",
			[]string{empty, changes("unsigned", "unsigned int", 4294967296, 0), changes("unsigned", "unsigned int", 4294967301, 5)}},
		// it takes part in gcc's test for duplicates with the bounds it has
		{"int", "case 5 ... 1: return 1; case 1: return 2;", "", []string{empty}},
		{"int", "case 5 ... 1: return 1; case 6 ... 8: return 2;", "", []string{empty}},
		{"int", "case 5 ... 1: return 1; case 0 ... 4: return 2;", "", []string{empty}},
		{"int", "case 5 ... 1: return 1; case 5: return 2;", "duplicate case value 5", []string{empty}},
		{"int", "case 5 ... 1: return 1; case 2 ... 7: return 2;", overlap, []string{empty}},
		{"int", "case 5 ... 1: return 1; case 0 ... 5: return 2;", overlap, []string{empty}},
		{"int", "case 5 ... 1: return 1; case 5 ... 1: return 2;", overlap, []string{empty, empty}},

		// two labels with a value in common; a range of one value is a value
		{"int", "case 1 ... 3: return 1; case 3: return 2;", "duplicate case value 3", nil},
		{"int", "case 2: return 1; case 2 ... 2: return 2;", "duplicate case value 2", nil},
		{"int", "case 2 ... 2: return 1; case 2: return 2;", "duplicate case value 2", nil},
		{"int", "case 1 ... 5: return 1; case 3 ... 3: return 2;", "duplicate case value 3", nil},
		{"int", "case 0x100000001LL ... 0x100000003LL: return 1; case 2: return 2;", "duplicate case value 2",
			[]string{changes("overflow in", "int", 4294967297, 1), changes("overflow in", "int", 4294967299, 3)}},
		{"int", "case 1 ... 3: return 1; case 2 ... 5: return 2;", overlap, nil},
		{"int", "case 3: return 2; case 1 ... 3: return 1;", overlap, nil},
		{"int", "case 4: return 1; case 1 ... 5: return 2;", overlap, nil},
		{"int", "case 1 ... 3: return 1; case 1 ... 3: return 2;", overlap, nil},
		{"int", "case 1 ... 5: return 1; case 0: return 2; case 6: return 3; case -3 ... 0: return 4;", overlap, nil},
		{"unsigned long", "case 1 ... 0x8000000000000000UL: return 1; case -1L ... -1L: return 2; case 0x7fffffffffffffffL ... -2L: return 3;", overlap, nil},
		{"__int128", "case 1 ... ((__int128)1 << 70): return 1; case ((__int128)1 << 69) ... ((__int128)1 << 80): return 2;", overlap, nil},

		// values that the type of the controlling expression does not have
		{"unsigned char", "case 250 ... 300: return 1;", "", []string{upper}},
		{"unsigned char", "case 300 ... 400: return 1;", "", []string{above}},
		{"unsigned char", "case 300: return 1;", "", []string{above}},
		{"signed char", "case -200 ... 200: return 1;", "", []string{lower, upper}},
		{"signed char", "case 100 ... 200: return 1; case -100 ... -57: return 2;", "", []string{upper}},
		{"signed char", "case -200: return 1; case 127: return 2; case 128: return 3;", "", []string{below, above}},
		{"unsigned short", "case 65530 ... 65540: return 1; case -5 ... -1: return 2; case 70000: return 3;", "", []string{below, upper, above}},
		{"_Bool", "case 0 ... 1: return 1;", "", nil},
		{"_Bool", "case 0 ... 5: return 1;", "", []string{upper}},
		// plain char is unsigned here
		{"char", "case 0 ... 127: return 2; case -128 ... -1: return 1; case 128 ... 255: return 3;", "", []string{below}},
		// not for a bit-field
		{"struct { unsigned b : 3; int c : 4; } s; switch (s.b) { case 6 ... 9: return 1; } int", "case 1: return 2;", "", nil},

		{"int", "case 1 ... x: return 1;", notInt, nil},
		{"int", "case 1.0 ... 3: return 1;", notInt, nil},
		{"int", "case 1 ... 3.5: return 1;", notInt, nil},
		{"int", "case (x, 2) ... 3: return 1;", notInt, nil},
		{"int", "case 1 ... : return 1;", "syntax error", nil},
		{"int", "case 1 ..  3: return 1;", "syntax error", nil},
		{"int", "case 1 ... 2, 3: return 1;", "syntax error", nil},
		{"int", "case 1 ... 2 ... 3: return 1;", "syntax error", nil},
		// "1...3" is one preprocessing number
		{"int", "case 1...3: return 1;", "too many decimal points in number", nil},
	} {
		src := "int f(void) {\n" + tt.ctl + " x = 0;\nswitch (x) { " + tt.body + " }\nreturn 0; }\n"
		err, warnings := compileWarnings(t, src)
		var want strings.Builder
		for _, w := range tt.warnings {
			want.WriteString("test.c:3: " + w + "\n")
		}
		if tt.err == "syntax error" || tt.err == "too many decimal points in number" { // the parser and the lexer print theirs too
			warnings = ""
		}
		if tt.err == "" && err != "" || !strings.Contains(err, tt.err) || warnings != want.String() {
			t.Errorf("%s: %s\n\tgot error %q, warnings %q\n\twant error %q, warnings %q", tt.ctl, tt.body, err, warnings, tt.err, want.String())
		}
	}
	if got := compileError(t, "int f(int x) { case 1 ... 3: return 1; }\n"); !strings.Contains(got, "label not within a switch statement") {
		t.Errorf("a range outside a switch: %q", got)
	}
}

// TestCaseRangeOptions: a case range is a GNU extension, which -pedantic
// reports and -pedantic-errors rejects; an empty range is a warning that has no
// option of its own; a label outside the type is -Wswitch-outside-range. With
// GASTON_CHECK_GCC gcc must agree on whether each compiles and warns.
//
// Not here: empty.c with -pedantic-errors. gcc rejects the range and also
// says that it is empty; gaston stops at the first, which it finds when it
// parses the program (gnuc.go), and does not get to the second.
func TestCaseRangeOptions(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"range.c":   "int f(int x) { switch (x) { case 1 ... 3: return 1; } return 0; }\n",
		"ext.c":     "int f(int x) { __extension__ ({ switch (x) { case 1 ... 3: return 1; } }); return 0; }\n",
		"empty.c":   "int f(int x) { switch (x) { case 5 ... 1: return 1; } return 0; }\n",
		"outside.c": "int f(unsigned char x) { switch (x) { case 250 ... 300: return 1; case 400: return 2; } return 0; }\n",
	})
	for _, tt := range []struct {
		file, opts     string
		fails, warning bool
	}{
		{"range.c", "", false, false}, {"range.c", "-std=c99", false, false}, {"range.c", "-Wall -Wextra", false, false},
		{"range.c", "-Werror", false, false}, {"range.c", "-pedantic", false, true}, {"range.c", "-std=c2x -pedantic", false, true},
		{"range.c", "-pedantic-errors", true, false}, {"range.c", "-Wpedantic -Werror", true, false},
		{"range.c", "-pedantic -Wno-pedantic", false, false}, {"range.c", "-pedantic-errors -w", false, false},
		{"ext.c", "-pedantic-errors", false, false},
		{"empty.c", "", false, true}, {"empty.c", "-w", false, false}, {"empty.c", "-Werror", true, false},
		{"empty.c", "-Wno-pedantic", false, true}, {"empty.c", "-pedantic", false, true},
		{"outside.c", "", false, true}, {"outside.c", "-w", false, false}, {"outside.c", "-Werror", true, false},
		{"outside.c", "-Wno-switch-outside-range", false, false}, {"outside.c", "-Werror=switch-outside-range", true, false},
		{"outside.c", "-Werror -Wno-error=switch-outside-range", false, true},
	} {
		args := append(strings.Fields(tt.opts), "-c", "-o", "/dev/null", tt.file)
		got := runIn(t, dir, bin, args...)
		if (got.status != 0) != tt.fails || strings.Contains(got.stderr, "warning:") != tt.warning {
			t.Errorf("%s %q: status %d, want failure %v, warning %v\n%s", tt.file, tt.opts, got.status, tt.fails, tt.warning, got.stderr)
		}
		if checkGcc() {
			if gcc := runIn(t, dir, "gcc", args...); (gcc.status != 0) != tt.fails || strings.Contains(gcc.stderr, "warning:") != tt.warning {
				t.Errorf("%s %q: gcc: status %d, want failure %v, warning %v\n%s", tt.file, tt.opts, gcc.status, tt.fails, tt.warning, gcc.stderr)
			}
		}
	}
}

// TestCaseRangeKnownSwitch: a switch whose value is the same in every
// execution goes to its label without a comparison, and what the label does
// not lead to is not compiled (deadcode.go). The value is found in a case
// range too, in the order of the type of the switch: of the functions a, b
// and c, the object refers to those that the chosen label leads to only.
// testdata/case_range_known.c runs such switches.
func TestCaseRangeKnownSwitch(t *testing.T) {
	for _, tt := range []struct{ body, want string }{
		{"switch (5) { case 1 ... 3: a(); break; case 4 ... 9: b(); break; default: c(); }", "b"},
		{"switch (0) { case 1 ... 3: a(); break; case 4 ... 9: b(); break; default: c(); }", "c"},
		{"switch (9) { case 1 ... 9: a(); break; case 10 ... 20: b(); break; default: c(); }", "a"},
		{"switch (10) { case 1 ... 9: a(); break; case 10 ... 20: b(); break; default: c(); }", "b"},
		{"switch (-5) { case -10 ... -1: b(); break; case 0 ... 10: a(); break; default: c(); }", "b"},
		{"switch (0xfffffff0u) { case 0 ... 5: a(); break; case 0x80000000u ... 0xffffffffu: b(); break; default: c(); }", "b"},
		{"switch (-1) { case 0 ... 5: a(); break; case -3 ... -1: b(); break; default: c(); }", "b"},
		{"switch (0x100000005L) { case 0 ... 0xffffffffL: a(); break; case 0x100000000L ... 0x1ffffffffL: b(); break; default: c(); }", "b"},
		{"switch (-1UL) { case 0 ... 0x7fffffffffffffffUL: a(); break; case 0x8000000000000000UL ... 0xffffffffffffffffUL: b(); break; default: c(); }", "b"},
		{"switch (-1L) { case -0x7fffffffffffffffL - 1 ... -1: a(); break; case 0 ... 0x7fffffffffffffffL: b(); break; default: c(); }", "a"},
		{"switch (2) { case 1 ... 3: a(); case 7: b(); break; default: c(); }", "a b"},
		{"switch (50) { case 1 ... 3: a(); break; case 60 ... 70: b(); break; }", ""},
		{"switch (4) { default: c(); break; case 4 ... 4: a(); break; case 5 ... 6: b(); }", "a"},
		{"switch ((a(), 7)) { case 5 ... 9: b(); break; default: c(); }", "a b"},
		{"switch (sizeof(long)) { case 1 ... 4: a(); break; case 5 ... 8: b(); break; default: c(); }", "b"},
		// an empty range has no value
		{"switch (5) { case 9 ... 1: a(); break; default: c(); }", "c"},
		// the value is not known: every label is reached
		{"switch (n) { case 1 ... 3: a(); break; case 4 ... 9: b(); break; default: c(); }", "a b c"},
	} {
		src := "void a(void), b(void), c(void);\nvoid f(int n) {\n" + tt.body + "\n}\n"
		var got []string
		quietly(t, func() error { got = undefinedIn(t, tt.body, src); return nil })
		slices.Sort(got)
		if strings.Join(got, " ") != tt.want {
			t.Errorf("%s\n\trefers to %v, want %s", tt.body, got, tt.want)
		}
	}
}
