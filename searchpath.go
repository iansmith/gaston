package main

import (
	"path/filepath"
	"slices"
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
	if !p.noStdInc && !slices.Contains(d.user, defaultLibcDir) {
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
