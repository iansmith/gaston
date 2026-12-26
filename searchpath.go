package main

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// searchpath.go: where #include looks, in GCC's order: the -iquote directories
// (quoted names only), -I, -isystem and the standard directories, the built-in
// headers, -idirafter. All from -isystem on are system directories.

// searchDirs is what the command line and the build give to look in.
type searchDirs struct {
	quote, user, system, after []string
}

// args returns the options that give GCC the same directories.
func (d searchDirs) args() []string {
	var args []string
	for _, o := range []struct {
		name string
		dirs []string
	}{{"-iquote", d.quote}, {"-I", d.user}, {"-isystem", d.system}, {"-idirafter", d.after}} {
		for _, dir := range o.dirs {
			args = append(args, o.name, dir)
		}
	}
	return args
}

// setSearch replaces the include search path. The standard directory libc/,
// which newPreprocessorStdInc adds, stays behind the -isystem ones.
func (p *preprocessor) setSearch(d searchDirs) {
	system := slices.Clone(d.system)
	if !p.noStdInc && defaultLibcDir != "" && !slices.Contains(d.user, defaultLibcDir) {
		system = append(system, defaultLibcDir)
	}
	// As in GCC a -I directory that is also a system one is searched where
	// the system one is.
	isSystem := func(dir string) bool {
		return slices.ContainsFunc(slices.Concat(d.system, d.after), func(s string) bool {
			return filepath.Clean(s) == filepath.Clean(dir)
		})
	}
	user := slices.DeleteFunc(slices.Clone(d.user), isSystem)
	p.includePaths = slices.Concat(d.quote, user, system, d.after)
	p.quoteDirs = len(d.quote)
	p.systemFrom = len(d.quote) + len(user)
	p.afterDirs = len(d.after)
}

// printSearch writes the directories as GCC's -v does, those that exist, each
// once. Configure scripts read them there. The built-in headers have none.
func (p *preprocessor) printSearch(w io.Writer) {
	quote := p.includePaths[:p.quoteDirs]
	list := func(dirs []string, seen map[string]bool) {
		for _, dir := range dirs {
			info, err := os.Stat(dir)
			if clean := filepath.Clean(dir); err == nil && info.IsDir() && !seen[clean] {
				seen[clean] = true
				fmt.Fprintf(w, " %s\n", dir)
			}
		}
	}
	fmt.Fprintln(w, `#include "..." search starts here:`)
	list(quote, map[string]bool{})
	fmt.Fprintln(w, "#include <...> search starts here:")
	list(p.includePaths[p.quoteDirs:], map[string]bool{})
	fmt.Fprintln(w, "End of search list.")
}

// undefineTarget returns the -U options that stand for -undef: every predefined
// macro but those the C standard names, which GCC keeps too.
func undefineTarget() defineFlags {
	var undef defineFlags
	pp := newPreprocessorStdInc(nil, nil, true)
	for _, name := range slices.Sorted(maps.Keys(pp.defines)) {
		if pp.defines[name].dynamic == nil && !strings.HasPrefix(name, "__STDC") {
			undef = append(undef, undefMark+name)
		}
	}
	return undef
}
