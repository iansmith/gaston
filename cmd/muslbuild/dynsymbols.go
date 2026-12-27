package main

import (
	"debug/elf"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
)

// The dynamic symbols of the shared library, which are its interface, must be
// those of the library that gcc builds: the same names, each of the same
// binding and kind and, for objects, size.

// dynamicSymbol describes one: "strong function", "weak object 8".
func dynamicSymbol(s elf.Symbol) string {
	strength := "strong"
	if elf.ST_BIND(s.Info) == elf.STB_WEAK {
		strength = "weak"
	}
	switch elf.ST_TYPE(s.Info) {
	case elf.STT_FUNC:
		return strength + " function"
	case elf.STT_OBJECT:
		return fmt.Sprintf("%s object %d", strength, s.Size)
	}
	return strength + " " + elf.ST_TYPE(s.Info).String()
}

// dynamicSymbols lists what a shared library defines.
func dynamicSymbols(name string) (map[string]string, error) {
	f, err := elf.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	syms, err := f.DynamicSymbols()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	out := map[string]string{}
	for _, s := range syms {
		if s.Section != elf.SHN_UNDEF {
			out[s.Name] = dynamicSymbol(s)
		}
	}
	return out, nil
}

// checkDynamicSymbols compares the library with the list of the reference, whose
// lines are a name and what dynamicSymbol says, and returns the number of
// differences.
func checkDynamicSymbols(w io.Writer, library, refFile string) (int, error) {
	got, err := dynamicSymbols(library)
	if err != nil {
		return 0, err
	}
	want := map[string]string{}
	if err := eachLine(refFile, func(f []string) error {
		if len(f) < 3 {
			return fmt.Errorf("want <symbol> <binding> <kind>")
		}
		want[f[0]] = strings.Join(f[1:], " ")
		return nil
	}); err != nil {
		return 0, err
	}
	var findings []string
	for name, w := range want {
		if g := got[name]; g != w {
			findings = append(findings, fmt.Sprintf("%s: %s, in the reference %s", name, orNone(g), w))
		}
	}
	for name, g := range got {
		if want[name] == "" {
			findings = append(findings, fmt.Sprintf("%s: %s, not in the reference", name, g))
		}
	}
	sort.Strings(findings)
	fmt.Fprintf(w, "dynamic symbols of %s: %d, in the reference %d, %d finding(s)\n", filepath.Base(library), len(got), len(want), len(findings))
	for _, f := range findings {
		fmt.Fprintf(w, "  FINDING: %s\n", f)
	}
	return len(findings), nil
}

func orNone(s string) string {
	if s == "" {
		return "not there"
	}
	return s
}
