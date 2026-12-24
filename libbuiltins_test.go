package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// gccBuiltin is a line of testdata/gcc13_library_builtins.txt.
type gccBuiltin struct{ std, typ string }

// gccLibraryBuiltins reads testdata/gcc13_library_builtins.txt: the type that
// gcc prints for each library function it has as a built-in function, and
// the standard that has it.
func gccLibraryBuiltins(t *testing.T) map[string]gccBuiltin {
	t.Helper()
	data, err := os.ReadFile("testdata/gcc13_library_builtins.txt")
	if err != nil {
		t.Fatal(err)
	}
	list := map[string]gccBuiltin{}
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Split(line, "\t"); len(f) == 3 && !strings.HasPrefix(line, "#") {
			list[f[0]] = gccBuiltin{f[1], f[2]}
		}
	}
	return list
}

// unwritable reports whether gaston cannot write the type typ of gcc.
func unwritable(typ string) bool {
	return strings.Contains(typ, "_Float") || strings.Contains(typ, "_Decimal")
}

// TestLibraryBuiltinList: libraryDecls has the library functions that gcc has
// as built-in functions, all of them that have a type gaston can write and no
// others, with gcc's types; and the functions whose type it cannot write are
// known as such where a call without a declaration would give them that type.
// With GASTON_CHECK_GCC the list itself is made again with the gcc of this
// host and compared.
func TestLibraryBuiltinList(t *testing.T) {
	gcc := gccLibraryBuiltins(t)
	// The declarations that gcc's types spell: the name goes before the
	// parameters.
	var src strings.Builder
	written := 0
	for name, b := range gcc {
		typ := b.typ
		if unwritable(typ) {
			// "int f()" is compatible with a function that returns int and
			// takes one such argument, which the promotions leave alone.
			intFunc := strings.HasPrefix(typ, "int(") && !strings.Contains(typ, ",")
			if untypedBuiltin(name) == intFunc {
				t.Errorf("%s, a %s: untypedBuiltin is %v", name, typ, !intFunc)
			}
			continue
		}
		written++
		ret, params, _ := strings.Cut(typ, "(")
		src.WriteString(ret + " " + name + "(" + strings.ReplaceAll(params, "__va_list", "__builtin_va_list") + ";\n")
	}
	if written != 450 || len(gcc) != 924 {
		t.Errorf("gcc's list has %d functions, %d with a type that gaston can write", len(gcc), written)
	}
	want, err := parseFuncDecls(src.String())
	if err != nil {
		t.Fatalf("gcc's types: %v", err)
	}
	have := libraryBuiltins()
	for name, d := range want {
		h := have[name]
		if h == nil {
			t.Errorf("%s is not in libraryDecls", name)
			continue
		}
		if len(h.Children) != len(d.Children) || h.NoProto != d.NoProto || !compatibleFuncs(h.Fn, d.Fn) {
			t.Errorf("%s: libraryDecls has another type than gcc's %s", name, gcc[name].typ)
		}
		if std := theLibraryTable().std[name]; std != gcc[name].std {
			t.Errorf("%s: libraryDecls has it under %s, gcc from -std=%s on", name, std, gcc[name].std)
		}
	}
	for name := range have {
		if want[name] == nil {
			t.Errorf("%s is in libraryDecls and not in gcc's list", name)
		}
	}
	for name := range untypedBuiltins() {
		if b, ok := gcc[name]; !ok || !unwritable(b.typ) {
			t.Errorf("%s is an untyped built-in function and not one of gcc's list", name)
		}
	}

	if os.Getenv("GASTON_CHECK_GCC") == "" {
		return
	}
	// The candidates: every name that the compiler proper has as __builtin_NAME.
	cc1, err := exec.Command("gcc", "-print-prog-name=cc1").Output()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(strings.TrimSpace(string(cc1)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, m := range regexp.MustCompile(`__builtin_([A-Za-z0-9_]+)`).FindAllSubmatch(binary, -1) {
		names[string(m[1])] = true
	}
	// Each declared with a type that no function has: gcc says which are
	// built-in functions, and of what type.
	var decls strings.Builder
	decls.WriteString("struct zz { int q; };\n")
	for name := range names {
		decls.WriteString("struct zz " + name + "(struct zz, struct zz, struct zz, struct zz, struct zz);\n")
	}
	// With no option gcc says which are built-in functions, and of what type;
	// with the strict standards, from the oldest on, which are so in each.
	now := map[string]gccBuiltin{}
	expected := regexp.MustCompile(`conflicting types for built-in function \x{2018}(\w+)\x{2019}; expected \x{2018}(.*)\x{2019} \[`)
	for _, std := range []string{"gnu", "c2x", "c17", "c11", "c99", "iso9899:199409", "c89"} {
		args := []string{"-fsyntax-only", "-x", "c", "-"}
		if std != "gnu" {
			args = append(args, "-std="+std)
		}
		cmd := exec.Command("gcc", args...)
		cmd.Stdin = strings.NewReader(decls.String())
		out, _ := cmd.CombinedOutput()
		for _, m := range expected.FindAllStringSubmatch(string(out), -1) {
			if b, ok := now[m[1]]; std == "gnu" || ok {
				b.std = std
				if std == "gnu" {
					b.typ = strings.Join(strings.Fields(m[2]), " ")
				}
				now[m[1]] = b
			}
		}
	}
	var diffs []string
	for name, b := range now {
		if gcc[name] != b {
			diffs = append(diffs, fmt.Sprintf("%s: gcc says %v, the list %v", name, b, gcc[name]))
		}
	}
	for name := range gcc {
		if _, ok := now[name]; !ok {
			diffs = append(diffs, name+": in the list and not a built-in function of this gcc")
		}
	}
	sort.Strings(diffs)
	if len(diffs) > 0 {
		t.Errorf("gcc on this host has another list (%d differences):\n%s", len(diffs), strings.Join(diffs[:min(len(diffs), 20)], "\n"))
	}
}
