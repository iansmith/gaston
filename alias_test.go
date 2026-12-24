package main

import (
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// aliasRows are files with aliases, and what gcc 13 has of the symbols v and
// f, or its error. Without the alias winning, v is there twice.
var aliasRows = []struct{ src, want string }{
	{"int t = 5; extern int v __attribute__((alias(\"t\"))); int v;", "v GLOBAL OBJECT"},
	{"int t = 5; int v; extern int v __attribute__((alias(\"t\")));", "v GLOBAL OBJECT"},
	{"int t = 5; extern int v __attribute__((alias(\"t\"))); int v = 1;", "v GLOBAL OBJECT"},
	{"int t = 5; int v = 1; extern int v __attribute__((alias(\"t\")));", "v GLOBAL OBJECT"},
	{"int t = 5; extern int v __attribute__((weak, alias(\"t\"))); int v;", "v WEAK OBJECT"},
	{"int t = 5; static int v __attribute__((alias(\"t\"))); int g(void) { return v; }", "v LOCAL OBJECT"},
	{"int t = 5; static int v; static int v __attribute__((alias(\"t\"))); int g(void) { return v; }", "v LOCAL OBJECT"},
	{"void t(void) {} static void f(void) __attribute__((alias(\"t\"))); void g(void) { f(); }", "f LOCAL FUNC"},
	{"static void t(void) {} extern void f(void) __attribute__((alias(\"t\")));", "f GLOBAL FUNC"},
	{"extern int f __attribute__((alias(\"v\"))); int t; extern int v __attribute__((alias(\"t\")));", "f GLOBAL OBJECT, v GLOBAL OBJECT"},
	{"int t asm(\"tt\"); extern int v __attribute__((alias(\"tt\")));", "v GLOBAL OBJECT"},
	{"extern int v __attribute__((weak));", ""},
	{"extern int v __attribute__((weak)); int g(void) { return v; }", "v WEAK NOTYPE"},
	{"extern int v __attribute__((weak)); int *p = &v;", "v WEAK NOTYPE"},

	{"void t(void) {} void f(void) {} extern void f(void) __attribute__((alias(\"t\")));", "redefinition of 'f'"},
	{"void t(void) {} extern void f(void) __attribute__((alias(\"t\"))); void f(void) {}", "redefinition of 'f'"},
	{"inline int f(void) { return 1; } void t(void) {} extern int f(void) __attribute__((alias(\"t\")));", "redefinition of 'f'"},
	{"extern inline __attribute__((gnu_inline)) int f(void) { return 1; } int t(void) { return 2; } int g(void) { return f(); } extern int f(void) __attribute__((weak, alias(\"t\")));", "f WEAK FUNC"},
	{"extern int t; extern int v __attribute__((alias(\"t\")));", "'v' aliased to undefined symbol 't'"},
	{"void t(void); extern void f(void) __attribute__((alias(\"t\")));", "'f' aliased to undefined symbol 't'"},
	{"int t asm(\"tt\"); extern int v __attribute__((alias(\"t\")));", "'v' aliased to undefined symbol 't'"},
	{"int t; extern void f(void) __attribute__((alias(\"t\")));", "'f' alias between function and variable is not supported"},
	{"void t(void) {} extern int v __attribute__((alias(\"t\")));", "'v' alias between function and variable is not supported"},
	{"extern int v __attribute__((alias(\"v\")));", "variable 'v' part of alias cycle"},
	{"void f(void) __attribute__((alias(\"f\")));", "function 'f' part of alias cycle"},
	{"int t; extern int v __attribute__((alias(\"t\"), section(\"x\")));", "section of alias 'v' must match section of its target"},
	{"int t __attribute__((section(\"x\"))); extern int v __attribute__((alias(\"t\"), section(\"x\")));", "v GLOBAL OBJECT"},
}

// TestAliasSymbols: an alias is one symbol, whatever else the file declares
// with its name, and an alias for nothing is gcc's error.
func TestAliasSymbols(t *testing.T) {
	symbols := func(obj string) string {
		f, err := elf.Open(obj)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		syms, err := f.Symbols()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range syms {
			if s.Name == "v" || s.Name == "f" {
				out = append(out, fmt.Sprintf("%s %s %s", s.Name, elf.ST_BIND(s.Info).String()[4:], elf.ST_TYPE(s.Info).String()[4:]))
			}
		}
		slices.Sort(out)
		return strings.Join(out, ", ")
	}
	dir := t.TempDir()
	c, o := filepath.Join(dir, "t.c"), filepath.Join(dir, "t.o")
	for _, tt := range aliasRows {
		if err := os.WriteFile(c, []byte(tt.src+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var got string
		if _, err := quietly(t, func() (err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("%v", r)
				}
			}()
			return compileObjPath(c, o, nil)
		}); err != nil {
			got = err.Error()
		} else {
			got = symbols(o)
		}
		if got != tt.want && got != c+":1: "+tt.want {
			t.Errorf("%s\n\tgot  %s\n\twant %s", tt.src, got, tt.want)
		}
		if checkGcc() {
			requireInterop(t)
			cmd := exec.Command("gcc", "-c", "-o", o, c)
			cmd.Env = append(os.Environ(), "LC_ALL=C")
			if out, err := cmd.CombinedOutput(); err != nil {
				got = string(out)
			} else {
				got = symbols(o)
			}
			if got != tt.want && !strings.Contains(got, "error: "+tt.want) {
				t.Errorf("%s\n\tgcc: %s\n\twant %s", tt.src, got, tt.want)
			}
		}
	}
}

// TestAliasDefined: what such a variable is in the program.
func TestAliasDefined(t *testing.T) {
	checkGccProgram(t, "testdata/alias/defined.want", "testdata/alias/defined.c")
}
