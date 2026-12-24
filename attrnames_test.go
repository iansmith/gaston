package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

// notAttributes are names that gcc 13 for AArch64 does not know: attributes of
// other targets, of other compilers, and inventions.
var notAttributes = []string{
	"stuff", "naked", "stdcall", "cdecl", "fastcall", "regparm", "ms_abi", "sysv_abi", "gcc_struct",
	"ms_struct",
	"dllimport", "dllexport", "interrupt", "interrupt_handler", "long_call", "nodiscard",
	"maybe_unused", "musttail", "counted_by", "hardbool", "flag_enum", "nodebug", "optnone",
}

func sortedNames(sets ...map[string]bool) []string {
	var names []string
	for _, set := range sets {
		for n := range set {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return names
}

// ignoredNames returns the names that cc reports as no attribute in src.
func ignoredNames(t *testing.T, cc, src string, opts ...string) (names []string, r ran) {
	t.Helper()
	dir := tree(t, map[string]string{"a.c": src})
	r = runIn(t, dir, cc, append(opts, "-c", "-o", os.DevNull, "a.c")...)
	for _, line := range strings.Split(r.stderr, "\n") {
		before, _, found := strings.Cut(line, " attribute directive ignored")
		if !found {
			continue
		}
		// gcc quotes with ‘’ in some locales and with '' in the C locale.
		name := before[strings.LastIndex(before, " ")+1:]
		names = append(names, strings.Trim(name, "'‘’"))
	}
	sort.Strings(names)
	return names, r
}

// TestAttributeNames: every attribute name is in one of three sets, and a
// name that is in none is reported as gcc reports it, with a warning of
// -Wattributes. GASTON_CHECK_GCC=1 asks gcc 13 whether it knows each name.
func TestAttributeNames(t *testing.T) {
	bin := driverBin(t)
	declare := func(names []string) string {
		var b strings.Builder
		for i, n := range names {
			fmt.Fprintf(&b, "int v%d __attribute__((%s));\n", i, withAttrArgs(n))
		}
		return b.String()
	}

	for n := range ignoredAttrs {
		if _, implemented := attrKinds[n]; implemented || unsupportedAttrs[n] {
			t.Errorf("%s is in two sets", n)
		}
	}
	for n := range unsupportedAttrs {
		if _, implemented := attrKinds[n]; implemented {
			t.Errorf("%s is in two sets", n)
		}
	}

	// Ignored: accepted, and nothing said, in either spelling.
	// Two are for a null statement, and gcc says that of them for a variable.
	ignored := sortedNames(ignoredAttrs)
	var both []string
	for _, n := range ignored {
		if n != "assume" && n != "fallthrough" {
			both = append(both, n, "__"+n+"__")
		}
	}
	if names, r := ignoredNames(t, bin, declare(both)); r.status != 0 || len(names) != 0 || r.stderr != "" {
		t.Errorf("ignored attributes: status %d, reported %v\n%s", r.status, names, r.stderr)
	}

	null := "a.c:1: warning: 'assume' attribute ignored\na.c:2: warning: 'fallthrough' attribute ignored\n"
	if _, r := ignoredNames(t, bin, declare([]string{"assume", "__fallthrough__"})); r.status != 0 || r.stderr != null {
		t.Errorf("attributes of a null statement: status %d\n%s", r.status, r.stderr)
	}

	// Not an attribute: a warning for each, and an error under -Werror.
	names, r := ignoredNames(t, bin, declare(notAttributes))
	want := append([]string(nil), notAttributes...)
	sort.Strings(want)
	if r.status != 0 || strings.Join(names, " ") != strings.Join(want, " ") {
		t.Errorf("unknown attributes: status %d, reported %v, want %v\n%s", r.status, names, want, r.stderr)
	}
	if want := "a.c:1: warning: 'stuff' attribute directive ignored\n"; !strings.HasPrefix(r.stderr, want) {
		t.Errorf("got %q, want it to start with %q", r.stderr, want)
	}

	// Not supported: an error each.
	for n := range unsupportedAttrs {
		if _, l := parseAttrs("int v __attribute__((" + withAttrArgs(n) + "));"); l.errors != 1 || !strings.Contains(l.firstError, "'"+n+"' is not supported") {
			t.Errorf("%s: %d errors (%s)", n, l.errors, l.firstError)
		}
	}

	if !checkGcc() {
		return
	}
	// gcc knows every name of the three sets, and none of the others:
	// ms_struct, for one, is an attribute of x86 only.
	var known []string
	for n := range attrKinds {
		known = append(known, n)
	}
	known = append(known, sortedNames(ignoredAttrs, unsupportedAttrs)...)
	if names, _ := ignoredNames(t, "gcc", declare(known), "-fmax-errors=0"); len(names) != 0 {
		t.Errorf("gcc does not know %v", names)
	}
	if names, _ := ignoredNames(t, "gcc", declare(notAttributes)); strings.Join(names, " ") != strings.Join(want, " ") {
		t.Errorf("gcc reports %v, want %v", names, want)
	}
}

// TestAttributeNameOptions: the warning for a name that is no attribute
// under the options that change it; the letters are gcc 13's.
func TestAttributeNameOptions(t *testing.T) {
	bin := driverBin(t)
	options := []string{
		"", "-Werror", "-Wno-attributes", "-w", "-Werror=attributes", "-Wno-error=attributes -Werror",
		"-pedantic-errors", "-Wall -Wextra", "-Wno-attributes -Werror", "-w -Werror=attributes",
	}
	const want = "pessepppss"
	dir := tree(t, map[string]string{"a.c": "int v __attribute__((stuff));\nvoid f(void) __attribute__((__stdcall__, unused));\n"})
	outcome := func(cc, opts string) (byte, string) {
		got := runIn(t, dir, cc, append(strings.Fields(opts), "-c", "-o", os.DevNull, "a.c")...)
		switch {
		case got.status != 0:
			return 'e', got.stderr
		case strings.Contains(got.stderr, "warning:"):
			return 'p', got.stderr
		}
		return 's', got.stderr
	}
	for i, opts := range options {
		c, said := outcome(bin, opts)
		if c != want[i] {
			t.Errorf("%q: %c, want %c\n%s", opts, c, want[i], said)
		}
		if checkGcc() {
			if g, gccSaid := outcome("gcc", opts); g != want[i] {
				t.Errorf("%q: gcc %c, the table has %c\n%s", opts, g, want[i], gccSaid)
			}
		}
	}
}

// TestPragmasDropped: the pragmas of GCC and of ISO C that do not change what
// a program does are dropped without a word.
func TestPragmasDropped(t *testing.T) {
	_, diags := ppFiles(t, map[string]string{"a.c": "#pragma GCC diagnostic push\n#pragma GCC optimize(\"O2\")\n#pragma GCC poison nothing\n" +
		"#pragma STDC FENV_ACCESS ON\n#pragma STDC FP_CONTRACT OFF\n#pragma omp parallel\nint v;\n"})
	if diags != "" {
		t.Errorf("got %s, want nothing", diags)
	}
}
