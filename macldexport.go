// macldexport.go — which of its symbols a file for macOS exports (GAST-156).
//
// What a program, a library or a plug-in exports is what another file finds
// in it when the program runs: the symbols that its object files define for
// all and do not hide. A command can say more. -exported_symbols_list names a
// file of the symbols that are exported, and then no other is;
// -unexported_symbols_list names one of symbols that are not. libtool passes
// the first for a library whose build says what its interface is. A line of
// such a file is a symbol as the object files have it (_name), or a pattern
// with *, ? and [...]; what follows a # is a comment.
//
// A symbol that is not exported is still what the files of the link share.
// In the file that is written it is a symbol of the file's own, as a hidden
// one is.
package main

import (
	"fmt"
	"os"
	"path"
	"strings"
)

// macNameSet is a list of symbols and of patterns for them.
type macNameSet struct {
	names    map[string]bool
	patterns []string
}

// macIsPattern reports whether a line of a list of symbols stands for more
// than one name.
func macIsPattern(line string) bool { return strings.ContainsAny(line, "*?[") }

func newMacNameSet(list []string) (macNameSet, error) {
	set := macNameSet{names: map[string]bool{}}
	for _, line := range list {
		if !macIsPattern(line) {
			set.names[line] = true
			continue
		}
		if _, err := path.Match(line, ""); err != nil {
			return set, fmt.Errorf("linker: '%s' in a list of symbols is not a pattern: a [ without its ]", line)
		}
		set.patterns = append(set.patterns, line)
	}
	return set, nil
}

func (set macNameSet) has(name string) bool {
	if set.names[name] {
		return true
	}
	for _, p := range set.patterns {
		if ok, _ := path.Match(p, name); ok {
			return true
		}
	}
	return false
}

// macSymbolList reads a file that lists symbols, one in a line.
func macSymbolList(option, file string) ([]string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("linker option '%s': %w", option, err)
	}
	var list []string
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "#")
		if line = strings.TrimSpace(line); line != "" {
			list = append(list, line)
		}
	}
	return list, nil
}

// exportLists reads the lists of the command, and checks the symbols that
// the first names: each has to be one that the link defines.
func (im *macImage) exportLists() error {
	var err error
	if im.exportOnly, err = newMacNameSet(im.opts.exportOnly); err != nil {
		return err
	}
	if im.exportNot, err = newMacNameSet(im.opts.exportNot); err != nil {
		return err
	}
	for _, name := range im.opts.exportOnly {
		if macIsPattern(name) {
			continue
		}
		switch g := im.link.globals[name]; {
		case g == nil || g.def == nil && g.lib == nil:
			return fmt.Errorf("linker: '%s' is to be exported, and nothing that is linked defines it", name)
		case g.def == nil:
			return fmt.Errorf("linker: '%s' is to be exported, and it is %s that has it and not what is linked", name, macWhere(g))
		case !g.def.ext && im.opts.warn != nil:
			im.opts.warn("'%s' is to be exported, and %s hides it: it is not exported", name, g.def.obj.name())
		}
	}
	return nil
}

// exported reports whether the definition s is one that other files find
// when the program runs.
func (im *macImage) exported(s *macSymbol) bool {
	if !s.ext {
		return false
	}
	if len(im.opts.exportOnly) > 0 && !im.exportOnly.has(s.name) {
		return false
	}
	return !im.exportNot.has(s.name)
}
